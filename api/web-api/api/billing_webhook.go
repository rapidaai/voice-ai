package web_api

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stripe/stripe-go/v83/webhook"

	"github.com/rapidaai/api/web-api/config"
	billing_stripe "github.com/rapidaai/api/web-api/internal/billing/stripe"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	internal_billing_service "github.com/rapidaai/api/web-api/internal/service/billing"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/connectors"
	pkg_errors "github.com/rapidaai/pkg/errors"
	"github.com/rapidaai/protos"
)

// BillingWebhook authenticates provider events and records their verified identity.
type BillingWebhook struct {
	cfg      *config.WebAppConfig
	logger   commons.Logger
	provider internal_service.BillingProvider
	service  internal_service.BillingProviderService
}

// NewBillingWebhook constructs intake for the backend-selected provider without network calls.
func NewBillingWebhook(cfg *config.WebAppConfig, logger commons.Logger, postgres connectors.PostgresConnector) *BillingWebhook {
	controller := &BillingWebhook{
		cfg: cfg, logger: logger, service: internal_billing_service.NewBillingProviderService(postgres),
	}
	if cfg.BillingConfig != nil && cfg.BillingConfig.Provider == "stripe" && cfg.BillingConfig.Stripe != nil {
		controller.provider = billing_stripe.NewProvider(cfg.BillingConfig.Stripe.SecretKey)
	}
	return controller
}

// Receive acknowledges an event only after its verified receipt has committed.
func (controller *BillingWebhook) Receive(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if controller.cfg.BillingConfig != nil && (c.Param("provider") != controller.cfg.BillingConfig.Provider || c.Param("provider") != "stripe") {
		failure := pkg_errors.BillingInvalidWebhook
		c.AbortWithStatusJSON(http.StatusBadRequest, commons.Response{Code: http.StatusBadRequest,
			Data: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.ErrorMessage}})
		return
	}
	if controller.cfg.BillingConfig == nil || controller.cfg.BillingConfig.Stripe == nil || controller.provider == nil ||
		strings.TrimSpace(controller.cfg.BillingConfig.Stripe.WebhookSecret) == "" || controller.cfg.ServiceID == 0 || controller.cfg.ServiceID > math.MaxInt64 {
		failure := pkg_errors.BillingProviderUnavailable
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, commons.Response{Code: http.StatusServiceUnavailable,
			Data: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.ErrorMessage}})
		return
	}
	payload, err := c.GetRawData()
	if err != nil {
		failure := pkg_errors.BillingInvalidWebhookBody
		c.AbortWithStatusJSON(http.StatusBadRequest, commons.Response{Code: http.StatusBadRequest,
			Data: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.ErrorMessage}})
		return
	}
	signature := c.GetHeader("Stripe-Signature")
	event, err := webhook.ConstructEvent(payload, signature, controller.cfg.BillingConfig.Stripe.WebhookSecret)
	isValid := err == nil && event.Object == "event" && event.Account == "" && event.Context == "" && event.Data != nil &&
		event.APIVersion == controller.cfg.BillingConfig.Stripe.APIVersion && event.Livemode == controller.cfg.BillingConfig.Stripe.Livemode
	// The SDK rejects old signatures; also reject future or ambiguous timestamps.
	timestamps := 0
	for _, part := range strings.Split(signature, ",") {
		if strings.HasPrefix(part, "t=") {
			timestamps++
			seconds, err := strconv.ParseInt(strings.TrimPrefix(part, "t="), 10, 64)
			if err != nil || seconds <= 0 || time.Unix(seconds, 0).After(time.Now().Add(webhook.DefaultTolerance)) {
				isValid = false
			}
		}
	}
	var object struct {
		ID string `json:"id"`
	}
	if event.Data != nil {
		if err := json.Unmarshal(event.Data.Raw, &object); err != nil {
			isValid = false
		}
	}
	if !isValid || timestamps != 1 || object.ID == "" || len(object.ID) > 255 || strings.TrimSpace(object.ID) != object.ID ||
		event.ID == "" || len(event.ID) > 255 || strings.TrimSpace(event.ID) != event.ID || event.Type == "" || len(event.Type) > 255 || event.Created <= 0 {
		failure := pkg_errors.BillingInvalidWebhook
		controller.logger.Warnf("billing webhook rejected: code=%s", failure.CodeString())
		c.AbortWithStatusJSON(http.StatusBadRequest, commons.Response{Code: http.StatusBadRequest,
			Data: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.ErrorMessage}})
		return
	}
	switch event.Type {
	case billing_stripe.EventCheckoutSessionCompleted,
		billing_stripe.EventCheckoutSessionExpired,
		billing_stripe.EventCustomerCreated,
		billing_stripe.EventCustomerUpdated,
		billing_stripe.EventInvoiceFinalized,
		billing_stripe.EventInvoicePaid,
		billing_stripe.EventInvoicePaymentFailed,
		billing_stripe.EventInvoicePaymentActionRequired,
		billing_stripe.EventInvoiceVoided,
		billing_stripe.EventInvoiceMarkedUncollectible,
		billing_stripe.EventInvoiceUpdated,
		billing_stripe.EventPaymentMethodUpdated:
	default:
		if !strings.HasPrefix(string(event.Type), "customer.tax_id.") && !strings.HasPrefix(string(event.Type), "customer.subscription.") &&
			!strings.HasPrefix(string(event.Type), "subscription_schedule.") {
			c.Status(http.StatusNoContent)
			return
		}
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	binding, err := controller.service.GetProviderBinding(ctx)
	var missing pkg_errors.BillingNotFoundError
	isMissing := errors.As(err, &missing)
	if err != nil && !isMissing {
		failure := pkg_errors.BillingProviderUnavailable
		controller.logger.Errorf("billing binding lookup failed: code=%s", failure.CodeString())
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, commons.Response{Code: http.StatusServiceUnavailable,
			Data: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.ErrorMessage}})
		return
	}
	accountID, livemode, err := controller.provider.Identity(ctx)
	if err != nil {
		failure := pkg_errors.BillingProviderUnavailable
		controller.logger.Errorf("billing provider identity failed: code=%s", failure.CodeString())
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, commons.Response{Code: http.StatusServiceUnavailable,
			Data: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.ErrorMessage}})
		return
	}
	if livemode != controller.cfg.BillingConfig.Stripe.Livemode {
		failure := pkg_errors.BillingBindingMismatch
		controller.logger.Errorf("billing provider mode mismatch: code=%s", failure.CodeString())
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, commons.Response{Code: http.StatusServiceUnavailable,
			Data: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.ErrorMessage}})
		return
	}
	if isMissing {
		binding, err = controller.service.CreateProviderBinding(ctx, controller.cfg.BillingConfig.Provider, accountID, controller.cfg.Env, livemode, controller.cfg.ServiceID)
		if err != nil {
			failure := pkg_errors.BillingProviderUnavailable
			controller.logger.Errorf("billing binding creation failed: code=%s", failure.CodeString())
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, commons.Response{Code: http.StatusServiceUnavailable,
				Data: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.ErrorMessage}})
			return
		}
	}
	if binding == nil || binding.ID != 1 || binding.Provider != controller.cfg.BillingConfig.Provider ||
		binding.ProviderAccountID != accountID || binding.Livemode != livemode || binding.Environment != controller.cfg.Env {
		failure := pkg_errors.BillingBindingMismatch
		controller.logger.Errorf("billing binding mismatch: code=%s", failure.CodeString())
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, commons.Response{Code: http.StatusServiceUnavailable,
			Data: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.ErrorMessage}})
		return
	}
	inserted, err := controller.service.RecordWebhook(ctx, binding.ID, event.ID, string(event.Type), object.ID, time.Unix(event.Created, 0).UTC(), controller.cfg.ServiceID)
	if err != nil {
		failure := pkg_errors.BillingWebhookRecordingFailed
		controller.logger.Errorf("billing webhook receipt failed: event=%s code=%s; provider retry required", event.ID, failure.CodeString())
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, commons.Response{Code: http.StatusServiceUnavailable,
			Data: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.ErrorMessage}})
		return
	}
	controller.logger.Infof("billing webhook received: event=%s type=%s duplicate=%t", event.ID, event.Type, !inserted)
	c.Status(http.StatusNoContent)
}
