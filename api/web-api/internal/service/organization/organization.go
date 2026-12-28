package internal_organization_service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	"github.com/rapidaai/pkg/authentication"
	pkg_errors "github.com/rapidaai/pkg/errors"
	gorm_models "github.com/rapidaai/pkg/models/gorm"
	type_enums "github.com/rapidaai/pkg/types/enums"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (service *organizationService) Create(ctx context.Context, auth authentication.Principal, name, size, industry string, contactEmail, contactName, contactPhone *string) (*internal_entity.Organization, error) {
	actor := gorm_models.Mutable{Status: type_enums.RECORD_ACTIVE, CreatedActorType: string(auth.Caller().Type), CreatedActorID: auth.Caller().ID}
	organization := &internal_entity.Organization{
		Audited: gorm_models.Audited{CreatedDate: gorm_models.TimeWrapper(time.Now().UTC())},
		Mutable: actor, Name: name, Size: size, Industry: industry,
	}
	if contactEmail != nil {
		organization.ContactEmail = *contactEmail
	}
	if contactName != nil {
		organization.ContactName = *contactName
	}
	if contactPhone != nil {
		organization.ContactPhone = *contactPhone
	}
	err := service.postgres.DB(ctx).Transaction(func(tx *gorm.DB) error {
		var ownerRole internal_entity.RoleDefinition
		if err := tx.Select("id").Where("id = ? AND status = ? AND scope_type = ? AND subject_type = ? AND organization_id IS NULL",
			internal_service.OrganizationOwnerRoleDefinitionID, type_enums.RECORD_ACTIVE, "ORGANIZATION", "USER").Take(&ownerRole).Error; err != nil {
			return fmt.Errorf("%s: %w", pkg_errors.OrganizationOwnerRoleLoadFailedMessage, err)
		}
		var plan internal_entity.BillingPlan
		if err := tx.Select("id").Where("slug = ? AND is_default = ? AND is_active = ?", "launch", true, true).Take(&plan).Error; err != nil {
			return fmt.Errorf("%s: %w", pkg_errors.OrganizationLaunchPlanLoadFailedMessage, err)
		}
		if err := tx.Create(organization).Error; err != nil {
			return fmt.Errorf("%s: %w", pkg_errors.OrganizationCreateFailedMessage, err)
		}
		owner := &internal_entity.UserOrganizationRole{
			Mutable: actor, UserAuthId: auth.Subject().ID, OrganizationId: organization.Id,
			RoleDefinitionID: ownerRole.Id, RoleScopeType: "ORGANIZATION", RoleSubjectType: "USER",
		}
		if err := tx.Create(owner).Error; err != nil {
			return fmt.Errorf("%s: %w", pkg_errors.OrganizationOwnerAssignmentFailedMessage, err)
		}
		subscription := &internal_entity.BillingSubscription{
			Mutable: actor, OrganizationID: organization.Id, BillingPlanID: plan.Id,
			BillingInterval: "monthly", CurrentPeriodStart: organization.CreatedDate,
		}
		if err := tx.Create(subscription).Error; err != nil {
			return fmt.Errorf("%s: %w", pkg_errors.OrganizationSubscriptionCreateFailedMessage, err)
		}
		event := &internal_entity.OrganizationAuditEvent{
			ActorAudit:     gorm_models.ActorAudit{CreatedActorType: string(auth.Caller().Type), CreatedActorID: auth.Caller().ID},
			OrganizationID: organization.Id, Action: "organization.created", Category: "ORGANIZATION", Outcome: "SUCCEEDED", Summary: "Organization created.",
		}
		if err := tx.Create(event).Error; err != nil {
			return fmt.Errorf("%s: %w", pkg_errors.OrganizationAuditCreateFailedMessage, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return organization, nil
}

func (service *organizationService) Get(ctx context.Context, organizationID uint64) (*internal_entity.Organization, error) {
	var organization internal_entity.Organization
	if err := service.postgres.DB(ctx).Where("id = ? AND status = ?", organizationID, type_enums.RECORD_ACTIVE).Take(&organization).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pkg_errors.OrganizationNotFoundError{}
		}
		return nil, err
	}
	return &organization, nil
}

func (service *organizationService) Update(ctx context.Context, auth authentication.Principal, organizationID uint64, name, industry, contactEmail, size, contactName, contactPhone *string) (*internal_entity.Organization, error) {
	changes := make(map[string]interface{})
	for _, field := range []struct {
		column string
		value  *string
	}{
		{"name", name}, {"size", size}, {"industry", industry},
		{"contact", contactEmail}, {"contact_name", contactName}, {"contact_phone", contactPhone},
	} {
		if field.value != nil {
			changes[field.column] = *field.value
		}
	}
	var organization internal_entity.Organization
	err := service.postgres.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = ?", organizationID, type_enums.RECORD_ACTIVE).Take(&organization).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return pkg_errors.OrganizationNotFoundError{}
			}
			return err
		}
		previous := map[string]string{
			"name": organization.Name, "size": organization.Size, "industry": organization.Industry,
			"contact": organization.ContactEmail, "contact_name": organization.ContactName, "contact_phone": organization.ContactPhone,
		}
		profileChanged, contactChanged := false, false
		for column, value := range changes {
			if previous[column] == value {
				delete(changes, column)
				continue
			}
			if strings.HasPrefix(column, "contact") {
				contactChanged = true
			} else {
				profileChanged = true
			}
		}
		if len(changes) == 0 {
			return nil
		}
		changes["updated_actor_type"] = string(auth.Caller().Type)
		changes["updated_actor_id"] = auth.Caller().ID
		changes["updated_date"] = time.Now().UTC()
		if err := tx.Model(&organization).Updates(changes).Error; err != nil {
			return fmt.Errorf("%s: %w", pkg_errors.OrganizationUpdateFailedMessage, err)
		}
		events := make([]*internal_entity.OrganizationAuditEvent, 0, 2)
		if profileChanged {
			events = append(events, &internal_entity.OrganizationAuditEvent{
				ActorAudit:     gorm_models.ActorAudit{CreatedActorType: string(auth.Caller().Type), CreatedActorID: auth.Caller().ID},
				OrganizationID: organizationID, Action: "organization.updated", Category: "ORGANIZATION", Outcome: "SUCCEEDED", Summary: "Organization profile updated.",
			})
		}
		if contactChanged {
			events = append(events, &internal_entity.OrganizationAuditEvent{
				ActorAudit:     gorm_models.ActorAudit{CreatedActorType: string(auth.Caller().Type), CreatedActorID: auth.Caller().ID},
				OrganizationID: organizationID, Action: "organization.contact.updated", Category: "ORGANIZATION", Outcome: "SUCCEEDED", Summary: "Organization contact updated.",
			})
		}
		if err := tx.Create(&events).Error; err != nil {
			return fmt.Errorf("%s: %w", pkg_errors.OrganizationAuditBatchCreateFailedMessage, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &organization, nil
}
