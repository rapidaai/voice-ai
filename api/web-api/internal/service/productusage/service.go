package internal_productusage_service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/connectors"
	gorm_model "github.com/rapidaai/pkg/models/gorm"
	"github.com/rapidaai/pkg/types"
	type_enums "github.com/rapidaai/pkg/types/enums"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrInvalidRequest  = errors.New("invalid product usage request")
	ErrProjectMismatch = errors.New("project does not belong to the authenticated organization")
)

type productUsageService struct {
	postgres connectors.PostgresConnector
	logger   commons.Logger
}

func NewProductUsageService(postgres connectors.PostgresConnector, logger commons.Logger) internal_service.ProductUsageService {
	return &productUsageService{postgres: postgres, logger: logger}
}

func (service *productUsageService) CreateProductUsage(ctx context.Context, auth authentication.Principal, input *protos.CreateProductUsageRequest) (*internal_entity.ProductUsage, error) {
	tenant := auth.Tenant()
	if tenant.OrganizationID == 0 || tenant.ProjectID == 0 {
		return nil, ErrProjectMismatch
	}

	usage, err := buildProductUsage(auth, tenant, input)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}

	err = service.postgres.DB(ctx).Transaction(func(tx *gorm.DB) error {
		var projectCount int64
		if countErr := tx.Model(&internal_entity.Project{}).
			Where("id = ? AND organization_id = ? AND status = ?", tenant.ProjectID, tenant.OrganizationID, type_enums.RECORD_ACTIVE).
			Count(&projectCount).Error; countErr != nil {
			return countErr
		}
		if projectCount != 1 {
			return ErrProjectMismatch
		}
		return tx.Create(&usage).Error
	})
	if err != nil {
		return nil, err
	}
	return &usage, nil
}

func (service *productUsageService) GetProductUsages(ctx context.Context, auth authentication.Principal, usageType string, criteria []*protos.Criteria, paginate *protos.Paginate) (int64, []*internal_entity.ProductUsage, error) {
	tenant := auth.Tenant()
	if tenant.OrganizationID == 0 || tenant.ProjectID == 0 {
		return 0, nil, ErrProjectMismatch
	}
	if _, ok := types.ProductUsageUnitFor(usageType); !ok {
		return 0, nil, fmt.Errorf("%w: usageType is required and must be supported", ErrInvalidRequest)
	}

	query := service.postgres.DB(ctx).
		Model(&internal_entity.ProductUsage{}).
		Where(
			"organization_id = ? AND project_id = ? AND usage_type = ? AND status = ?",
			tenant.OrganizationID,
			tenant.ProjectID,
			usageType,
			type_enums.RECORD_ACTIVE,
		)
	for index, criterion := range criteria {
		if criterion == nil || strings.TrimSpace(criterion.GetKey()) == "" || strings.TrimSpace(criterion.GetValue()) == "" {
			continue
		}

		switch strings.TrimSpace(criterion.GetKey()) {
		case "id":
			if logic := strings.TrimSpace(criterion.GetLogic()); logic != "" && logic != "=" {
				return 0, nil, fmt.Errorf("%w: criterias[%d]: id only supports equality", ErrInvalidRequest, index)
			}
			value, parseErr := strconv.ParseUint(criterion.GetValue(), 10, 64)
			if parseErr != nil || value == 0 {
				return 0, nil, fmt.Errorf("%w: criterias[%d]: id must be a positive integer", ErrInvalidRequest, index)
			}
			query = query.Where("id = ?", value)
		case "usages":
			value, parseErr := strconv.ParseInt(criterion.GetValue(), 10, 64)
			if parseErr != nil {
				return 0, nil, fmt.Errorf("%w: criterias[%d]: usages must be an integer", ErrInvalidRequest, index)
			}
			switch strings.TrimSpace(criterion.GetLogic()) {
			case ">":
				query = query.Where("usages > ?", value)
			case ">=":
				query = query.Where("usages >= ?", value)
			case "<":
				query = query.Where("usages < ?", value)
			case "<=":
				query = query.Where("usages <= ?", value)
			case "", "=":
				query = query.Where("usages = ?", value)
			default:
				return 0, nil, fmt.Errorf("%w: criterias[%d]: usages has an unsupported comparison", ErrInvalidRequest, index)
			}
		case "unit":
			switch strings.TrimSpace(criterion.GetLogic()) {
			case "contains":
				query = query.Where("unit LIKE ?", "%"+criterion.GetValue()+"%")
			case "", "=":
				query = query.Where("unit = ?", criterion.GetValue())
			default:
				return 0, nil, fmt.Errorf("%w: criterias[%d]: unit has an unsupported comparison", ErrInvalidRequest, index)
			}
		case "occurredAt":
			value, parseErr := time.Parse(time.RFC3339Nano, criterion.GetValue())
			if parseErr != nil {
				return 0, nil, fmt.Errorf("%w: criterias[%d]: occurredAt must be RFC3339", ErrInvalidRequest, index)
			}
			switch strings.TrimSpace(criterion.GetLogic()) {
			case ">":
				query = query.Where("occurred_at > ?", value.UTC())
			case ">=":
				query = query.Where("occurred_at >= ?", value.UTC())
			case "<":
				query = query.Where("occurred_at < ?", value.UTC())
			case "<=":
				query = query.Where("occurred_at <= ?", value.UTC())
			case "", "=":
				query = query.Where("occurred_at = ?", value.UTC())
			default:
				return 0, nil, fmt.Errorf("%w: criterias[%d]: occurredAt has an unsupported comparison", ErrInvalidRequest, index)
			}
		default:
			return 0, nil, fmt.Errorf("%w: criterias[%d] has unsupported key %q", ErrInvalidRequest, index, criterion.GetKey())
		}
	}

	var count int64
	usages := make([]*internal_entity.ProductUsage, 0)
	result := query.
		Scopes(gorm_model.Paginate(gorm_model.NewPaginated(
			paginate.GetPage(),
			paginate.GetPageSize(),
			&count,
			query,
		))).
		Order(clause.OrderByColumn{Column: clause.Column{Name: "occurred_at"}, Desc: true}).
		Order(clause.OrderByColumn{Column: clause.Column{Name: "id"}, Desc: true}).
		Find(&usages)
	if result.Error != nil {
		return count, nil, result.Error
	}
	return count, usages, nil
}

func (service *productUsageService) GetOrganizationUsages(ctx context.Context, auth authentication.Principal, criteria []*protos.Criteria, paginate *protos.Paginate) (int64, []*internal_entity.ProductUsage, error) {
	tenant := auth.Tenant()
	if tenant.OrganizationID == 0 {
		return 0, nil, ErrInvalidRequest
	}

	query := service.postgres.DB(ctx).
		Model(&internal_entity.ProductUsage{}).
		Where("organization_id = ? AND status = ?", tenant.OrganizationID, type_enums.RECORD_ACTIVE)
	for index, criterion := range criteria {
		if criterion == nil || strings.TrimSpace(criterion.GetKey()) == "" || strings.TrimSpace(criterion.GetValue()) == "" {
			continue
		}

		switch strings.TrimSpace(criterion.GetKey()) {
		case "id", "projectId":
			if logic := strings.TrimSpace(criterion.GetLogic()); logic != "" && logic != "=" {
				return 0, nil, fmt.Errorf("%w: criterias[%d]: %s only supports equality", ErrInvalidRequest, index, criterion.GetKey())
			}
			value, parseErr := strconv.ParseUint(criterion.GetValue(), 10, 64)
			if parseErr != nil || value == 0 {
				return 0, nil, fmt.Errorf("%w: criterias[%d]: %s must be a positive integer", ErrInvalidRequest, index, criterion.GetKey())
			}
			if criterion.GetKey() == "id" {
				query = query.Where("id = ?", value)
			} else {
				query = query.Where("project_id = ?", value)
			}
		case "usageType", "unit":
			column := "usage_type"
			if criterion.GetKey() == "unit" {
				column = "unit"
			}
			switch strings.TrimSpace(criterion.GetLogic()) {
			case "contains":
				query = query.Where(column+" LIKE ?", "%"+criterion.GetValue()+"%")
			case "", "=":
				query = query.Where(column+" = ?", criterion.GetValue())
			default:
				return 0, nil, fmt.Errorf("%w: criterias[%d]: %s has an unsupported comparison", ErrInvalidRequest, index, criterion.GetKey())
			}
		case "usages":
			value, parseErr := strconv.ParseInt(criterion.GetValue(), 10, 64)
			if parseErr != nil {
				return 0, nil, fmt.Errorf("%w: criterias[%d]: usages must be an integer", ErrInvalidRequest, index)
			}
			switch strings.TrimSpace(criterion.GetLogic()) {
			case ">":
				query = query.Where("usages > ?", value)
			case ">=":
				query = query.Where("usages >= ?", value)
			case "<":
				query = query.Where("usages < ?", value)
			case "<=":
				query = query.Where("usages <= ?", value)
			case "", "=":
				query = query.Where("usages = ?", value)
			default:
				return 0, nil, fmt.Errorf("%w: criterias[%d]: usages has an unsupported comparison", ErrInvalidRequest, index)
			}
		case "occurredAt":
			value, parseErr := time.Parse(time.RFC3339Nano, criterion.GetValue())
			if parseErr != nil {
				return 0, nil, fmt.Errorf("%w: criterias[%d]: occurredAt must be RFC3339", ErrInvalidRequest, index)
			}
			switch strings.TrimSpace(criterion.GetLogic()) {
			case ">":
				query = query.Where("occurred_at > ?", value.UTC())
			case ">=":
				query = query.Where("occurred_at >= ?", value.UTC())
			case "<":
				query = query.Where("occurred_at < ?", value.UTC())
			case "<=":
				query = query.Where("occurred_at <= ?", value.UTC())
			case "", "=":
				query = query.Where("occurred_at = ?", value.UTC())
			default:
				return 0, nil, fmt.Errorf("%w: criterias[%d]: occurredAt has an unsupported comparison", ErrInvalidRequest, index)
			}
		default:
			return 0, nil, fmt.Errorf("%w: criterias[%d] has unsupported key %q", ErrInvalidRequest, index, criterion.GetKey())
		}
	}

	var count int64
	usages := make([]*internal_entity.ProductUsage, 0)
	result := query.
		Scopes(gorm_model.Paginate(gorm_model.NewPaginated(
			paginate.GetPage(),
			paginate.GetPageSize(),
			&count,
			query,
		))).
		Order(clause.OrderByColumn{Column: clause.Column{Name: "occurred_at"}, Desc: true}).
		Order(clause.OrderByColumn{Column: clause.Column{Name: "id"}, Desc: true}).
		Find(&usages)
	if result.Error != nil {
		return count, nil, result.Error
	}
	return count, usages, nil
}

func (service *productUsageService) GetOrganizationUsageSummary(ctx context.Context, organizationID, projectID uint64, usageType, unit string, from, to time.Time) ([]*internal_entity.UsageTotal, error) {
	db := service.postgres.DB(ctx)
	if projectID != 0 {
		var project internal_entity.Project
		if err := db.Select("id").Where("id = ? AND organization_id = ? AND status = ?", projectID, organizationID, type_enums.RECORD_ACTIVE).Take(&project).Error; err != nil {
			return nil, err
		}
	}
	query := db.Model(&internal_entity.ProductUsage{}).
		Select("project_id, usage_type, unit, SUM(usages) AS total, COUNT(*) AS event_count").
		Where("organization_id = ? AND status = ? AND occurred_at >= ? AND occurred_at < ?", organizationID, type_enums.RECORD_ACTIVE, from, to)
	if projectID != 0 {
		query = query.Where("project_id = ?", projectID)
	}
	if usageType != "" {
		query = query.Where("usage_type = ?", usageType)
	}
	if unit != "" {
		query = query.Where("unit = ?", unit)
	}
	totals := make([]*internal_entity.UsageTotal, 0)
	if err := query.Group("project_id, usage_type, unit").Order("project_id, usage_type, unit").Scan(&totals).Error; err != nil {
		return nil, err
	}
	return totals, nil
}

func (service *productUsageService) GetDashboardUsage(ctx context.Context, auth authentication.Principal, fromDate, toDate time.Time) (*protos.DashboardUsageSection, error) {
	tenant := auth.Tenant()
	if tenant.OrganizationID == 0 || tenant.ProjectID == 0 {
		return nil, ErrProjectMismatch
	}
	if !fromDate.Before(toDate) {
		return nil, fmt.Errorf("%w: dashboard range must have positive duration", ErrInvalidRequest)
	}

	type usageTotal struct {
		UsageType string
		Total     int64
	}
	var totals []usageTotal
	if err := service.postgres.DB(ctx).
		Model(&internal_entity.ProductUsage{}).
		Select("usage_type, SUM(usages) AS total").
		Where(
			"organization_id = ? AND project_id = ? AND status = ? AND unit = ? AND occurred_at >= ? AND occurred_at < ?",
			tenant.OrganizationID,
			tenant.ProjectID,
			type_enums.RECORD_ACTIVE,
			types.ProductUsageUnitNanosecond,
			fromDate.UTC(),
			toDate.UTC(),
		).
		Group("usage_type").
		Scan(&totals).Error; err != nil {
		return nil, err
	}

	components := []struct {
		usageType string
		component protos.DashboardUsageComponent
	}{
		{string(types.ProductUsageSTTDuration), protos.DashboardUsageComponent_DASHBOARD_USAGE_COMPONENT_STT},
		{string(types.ProductUsageTTSDuration), protos.DashboardUsageComponent_DASHBOARD_USAGE_COMPONENT_TTS},
		{string(types.ProductUsageLLMDuration), protos.DashboardUsageComponent_DASHBOARD_USAGE_COMPONENT_LLM},
		{string(types.ProductUsageVADDuration), protos.DashboardUsageComponent_DASHBOARD_USAGE_COMPONENT_VAD},
		{string(types.ProductUsageEOSDuration), protos.DashboardUsageComponent_DASHBOARD_USAGE_COMPONENT_EOS},
		{string(types.ProductUsageDenoiseDuration), protos.DashboardUsageComponent_DASHBOARD_USAGE_COMPONENT_DENOISING},
	}
	supportedTypes := make(map[string]struct{}, len(components))
	for _, definition := range components {
		supportedTypes[definition.usageType] = struct{}{}
	}
	totalByType := make(map[string]int64, len(totals))
	for _, total := range totals {
		if _, ok := supportedTypes[total.UsageType]; !ok {
			if service.logger != nil {
				service.logger.Warnf("ignoring unsupported dashboard product usage type %q", total.UsageType)
			}
			continue
		}
		totalByType[total.UsageType] = total.Total
	}
	if len(totalByType) == 0 {
		return &protos.DashboardUsageSection{State: protos.DashboardSectionState_DASHBOARD_SECTION_STATE_EMPTY}, nil
	}

	section := &protos.DashboardUsageSection{State: protos.DashboardSectionState_DASHBOARD_SECTION_STATE_READY}
	for _, definition := range components {
		nanoseconds := totalByType[definition.usageType]
		if nanoseconds < 0 {
			nanoseconds = 0
		}
		durationMilliseconds, err := utils.Int64ToUint64(nanoseconds / int64(time.Millisecond))
		if err != nil {
			return nil, fmt.Errorf("convert %s dashboard usage duration: %w", definition.usageType, err)
		}
		section.Components = append(section.Components, &protos.DashboardComponentUsage{
			Component:  definition.component,
			DurationMs: durationMilliseconds,
		})
	}
	return section, nil
}

func buildProductUsage(auth authentication.Principal, tenant authentication.Tenant, input *protos.CreateProductUsageRequest) (internal_entity.ProductUsage, error) {
	if input == nil {
		return internal_entity.ProductUsage{}, errors.New("usage is required")
	}
	if input.GetUsages() <= 0 {
		return internal_entity.ProductUsage{}, errors.New("usages must be positive")
	}
	if err := types.ValidateProductUsage(input.GetUsageType(), input.GetUnit()); err != nil {
		return internal_entity.ProductUsage{}, err
	}
	if input.GetOccurredAt() == nil {
		return internal_entity.ProductUsage{}, errors.New("occurredAt is required")
	}
	if err := input.GetOccurredAt().CheckValid(); err != nil {
		return internal_entity.ProductUsage{}, fmt.Errorf("occurredAt is invalid: %w", err)
	}

	actor := auth.Caller()
	return internal_entity.ProductUsage{
		Mutable: gorm_model.Mutable{
			Status:           type_enums.RECORD_ACTIVE,
			CreatedActorType: string(actor.Type),
			CreatedActorID:   actor.ID,
		},
		Organizational: gorm_model.Organizational{
			OrganizationId: tenant.OrganizationID,
			ProjectId:      tenant.ProjectID,
		},
		UsageType:  input.GetUsageType(),
		Usages:     input.GetUsages(),
		Unit:       input.GetUnit(),
		OccurredAt: gorm_model.TimeWrapper(input.GetOccurredAt().AsTime().UTC().Truncate(time.Microsecond)),
	}, nil
}
