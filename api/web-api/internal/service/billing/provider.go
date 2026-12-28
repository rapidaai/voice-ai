// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_billing_service

import (
	"context"
	"errors"
	"fmt"
	"time"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	"github.com/rapidaai/pkg/connectors"
	pkg_errors "github.com/rapidaai/pkg/errors"
	gorm_model "github.com/rapidaai/pkg/models/gorm"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// NewBillingProviderService constructs persistence for verified provider identity and events.
func NewBillingProviderService(postgres connectors.PostgresConnector) internal_service.BillingProviderService {
	return &billingService{postgres: postgres}
}

func (service *billingService) GetProviderBinding(ctx context.Context) (*internal_entity.BillingProviderBinding, error) {
	var binding internal_entity.BillingProviderBinding
	err := service.postgres.DB(ctx).Where("id = ?", 1).Take(&binding).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, pkg_errors.BillingNotFoundError{}
	}
	if err != nil {
		return nil, pkg_errors.BillingProviderUnavailableError{Cause: fmt.Errorf("%s: %w", pkg_errors.BillingBindingLoadFailedMessage, err)}
	}
	return &binding, nil
}

func (service *billingService) CreateProviderBinding(ctx context.Context, provider, accountID, environment string, livemode bool, serviceID uint64) (*internal_entity.BillingProviderBinding, error) {
	candidate := internal_entity.BillingProviderBinding{
		ID: 1, Provider: provider, ProviderAccountID: accountID, Environment: environment, Livemode: livemode,
		CreatedDate: gorm_model.TimeWrapper(time.Now().UTC()),
		ActorAudit:  gorm_model.ActorAudit{CreatedActorType: "service", CreatedActorID: serviceID},
	}
	if err := service.postgres.DB(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).Create(&candidate).Error; err != nil {
		return nil, pkg_errors.BillingProviderUnavailableError{Cause: fmt.Errorf("%s: %w", pkg_errors.BillingBindingCreateFailedMessage, err)}
	}
	return service.GetProviderBinding(ctx)
}

func (service *billingService) RecordWebhook(ctx context.Context, bindingID uint64, eventID, eventType, objectID string, created time.Time, serviceID uint64) (bool, error) {
	receivedAt := gorm_model.TimeWrapper(time.Now().UTC())
	event := internal_entity.BillingWebhookEvent{
		ProviderBindingID: bindingID, ProviderEventID: eventID, Type: eventType, ProviderObjectID: objectID,
		Created: gorm_model.TimeWrapper(created.UTC()), ReceivedAt: receivedAt, NextAttemptAt: &receivedAt,
		Attempts: 0, Outcome: "PENDING",
		ActorAudit: gorm_model.ActorAudit{CreatedActorType: "service", CreatedActorID: serviceID},
	}
	result := service.postgres.DB(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "provider_event_id"}}, DoNothing: true,
	}).Create(&event)
	if result.Error != nil {
		return false, pkg_errors.BillingWebhookRecordingError{Cause: fmt.Errorf("%s: %w", pkg_errors.BillingWebhookRecordFailedMessage, result.Error)}
	}
	return result.RowsAffected == 1, nil
}
