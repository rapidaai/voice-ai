package internal_organization_service

import (
	"context"
	"fmt"
	"strings"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	internal_accessmanagement "github.com/rapidaai/api/web-api/internal/service/accessmanagement"
	"github.com/rapidaai/pkg/authentication"
	pkg_errors "github.com/rapidaai/pkg/errors"
	gorm_models "github.com/rapidaai/pkg/models/gorm"
	type_enums "github.com/rapidaai/pkg/types/enums"
	"github.com/rapidaai/protos"
)

func (service *organizationService) List(ctx context.Context, auth authentication.Principal, name string, paginate *protos.Paginate) (int64, []*internal_entity.Organization, error) {
	db := service.postgres.DB(ctx)
	memberships := db.Table("user_organization_roles").
		Joins("JOIN organizations ON organizations.id = user_organization_roles.organization_id AND organizations.status = ?", type_enums.RECORD_ACTIVE).
		Joins("JOIN role_definitions ON role_definitions.id = user_organization_roles.role_definition_id AND role_definitions.status = ? AND role_definitions.scope_type = ? AND role_definitions.subject_type = ?", type_enums.RECORD_ACTIVE, internal_accessmanagement.ScopeOrganization, internal_accessmanagement.SubjectUser).
		Where("user_organization_roles.status = ? AND user_organization_roles.role_scope_type = ? AND user_organization_roles.role_subject_type = ?", type_enums.RECORD_ACTIVE, internal_accessmanagement.ScopeOrganization, internal_accessmanagement.SubjectUser).
		Where("(role_definitions.definition_type = ? AND role_definitions.organization_id IS NULL) OR (role_definitions.definition_type = ? AND role_definitions.organization_id = user_organization_roles.organization_id)", internal_accessmanagement.DefinitionBuiltIn, internal_accessmanagement.DefinitionCustom).
		Joins("JOIN user_auths ON user_auths.id = user_organization_roles.user_auth_id AND user_auths.status = ?", type_enums.RECORD_ACTIVE).Select("user_organization_roles.organization_id").
		Where("user_organization_roles.user_auth_id = ?", auth.Subject().ID)
	query := db.Model(&internal_entity.Organization{}).
		Where("organizations.status = ? AND organizations.id IN (?)", type_enums.RECORD_ACTIVE, memberships)
	if name != "" {
		pattern := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(name)
		query = query.Where("LOWER(organizations.name) LIKE LOWER(?) ESCAPE '!'", "%"+pattern+"%")
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0, nil, fmt.Errorf("%s: %w", pkg_errors.OrganizationCountFailedMessage, err)
	}
	organizations := make([]*internal_entity.Organization, 0)
	if err := query.Select("organizations.id, organizations.name, organizations.size, organizations.industry, organizations.created_date").
		Scopes(gorm_models.Paginate(gorm_models.NewPaginated(paginate.GetPage(), paginate.GetPageSize(), nil, query))).
		Order("organizations.id ASC").Find(&organizations).Error; err != nil {
		return 0, nil, fmt.Errorf("%s: %w", pkg_errors.OrganizationListFailedMessage, err)
	}
	return count, organizations, nil
}

func (service *organizationService) ListAuditEvents(ctx context.Context, auth authentication.Principal, filters internal_service.OrganizationAuditQuery, paginate *protos.Paginate) (int64, []*internal_entity.OrganizationAuditEvent, error) {
	organizationID := auth.Tenant().OrganizationID
	db := service.postgres.DB(ctx)
	query := db.Model(&internal_entity.OrganizationAuditEvent{}).
		Where("organization_id = ? AND created_date >= ? AND created_date < ?", organizationID, filters.FromDate, filters.ToDate)
	if filters.Category != "" {
		query = query.Where("category = ?", filters.Category)
	}
	if filters.Outcome != "" {
		query = query.Where("outcome = ?", filters.Outcome)
	}
	if filters.ActorID != nil {
		if *filters.ActorID == 0 {
			query = query.Where("created_actor_type = ?", "system")
		} else {
			query = query.Where("created_actor_type IN ? AND created_actor_id = ?", []string{"user", "service"}, *filters.ActorID)
		}
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0, nil, fmt.Errorf("%s: %w", pkg_errors.OrganizationAuditCountFailedMessage, err)
	}
	events := make([]*internal_entity.OrganizationAuditEvent, 0)
	if err := query.Scopes(gorm_models.Paginate(gorm_models.NewPaginated(paginate.GetPage(), paginate.GetPageSize(), nil, query))).
		Order("created_date DESC, id DESC").Find(&events).Error; err != nil {
		return 0, nil, fmt.Errorf("%s: %w", pkg_errors.OrganizationAuditListFailedMessage, err)
	}
	actorsByID := make(map[uint64]internal_entity.UserAuth)
	if filters.ShowActorDetails {
		actorIDs := make([]uint64, 0, len(events))
		for _, event := range events {
			if event.CreatedActorType == "user" {
				actorIDs = append(actorIDs, event.CreatedActorID)
			}
		}
		if len(actorIDs) > 0 {
			memberships := db.Table("user_organization_roles").
				Joins("JOIN organizations ON organizations.id = user_organization_roles.organization_id AND organizations.status = ?", type_enums.RECORD_ACTIVE).
				Joins("JOIN role_definitions ON role_definitions.id = user_organization_roles.role_definition_id AND role_definitions.status = ? AND role_definitions.scope_type = ? AND role_definitions.subject_type = ?", type_enums.RECORD_ACTIVE, internal_accessmanagement.ScopeOrganization, internal_accessmanagement.SubjectUser).
				Where("user_organization_roles.status = ? AND user_organization_roles.role_scope_type = ? AND user_organization_roles.role_subject_type = ?", type_enums.RECORD_ACTIVE, internal_accessmanagement.ScopeOrganization, internal_accessmanagement.SubjectUser).
				Where("(role_definitions.definition_type = ? AND role_definitions.organization_id IS NULL) OR (role_definitions.definition_type = ? AND role_definitions.organization_id = user_organization_roles.organization_id)", internal_accessmanagement.DefinitionBuiltIn, internal_accessmanagement.DefinitionCustom).
				Joins("JOIN user_auths ON user_auths.id = user_organization_roles.user_auth_id AND user_auths.status = ?", type_enums.RECORD_ACTIVE).Select("user_organization_roles.user_auth_id").
				Where("user_organization_roles.organization_id = ?", organizationID)
			var actors []internal_entity.UserAuth
			if err := db.Select("id, name, email").Where("id IN ? AND id IN (?)", actorIDs, memberships).Find(&actors).Error; err != nil {
				return 0, nil, fmt.Errorf("%s: %w", pkg_errors.OrganizationAuditActorsLoadFailedMessage, err)
			}
			for _, actor := range actors {
				actorsByID[actor.Id] = actor
			}
		}
	}
	for _, event := range events {
		if event.CreatedActorType == "user" {
			actor := actorsByID[event.CreatedActorID]
			event.ActorName, event.ActorEmail = actor.Name, actor.Email
		}
	}
	return count, events, nil
}
