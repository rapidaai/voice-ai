package billing_stripe

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v83"

	internal_service "github.com/rapidaai/api/web-api/internal/service"
	pkg_errors "github.com/rapidaai/pkg/errors"
)

type provider struct {
	client *stripe.Client
}

// NewProvider constructs the deployment's Stripe client without contacting the provider.
func NewProvider(secretKey string) internal_service.BillingProvider {
	backend := stripe.GetBackendWithConfig(stripe.APIBackend, &stripe.BackendConfig{
		HTTPClient:        &http.Client{Timeout: 10 * time.Second},
		MaxNetworkRetries: stripe.Int64(0),
		LeveledLogger:     &stripe.LeveledLogger{Level: stripe.LevelNull},
	})
	return &provider{
		client: stripe.NewClient(secretKey, stripe.WithBackends(&stripe.Backends{API: backend})),
	}
}

// Identity reads the merchant and mode using the same deployment credential.
func (provider *provider) Identity(ctx context.Context) (string, bool, error) {
	account, err := provider.client.V1Accounts.Retrieve(ctx, nil)
	if err != nil {
		return "", false, pkg_errors.BillingProviderUnavailableError{Cause: err}
	}
	if account == nil || !strings.HasPrefix(account.ID, "acct_") || len(account.ID) <= len("acct_") || len(account.ID) > 255 {
		return "", false, pkg_errors.BillingProviderUnavailableError{}
	}
	// Account has no mode field. Balance reports the mode authenticated by this key.
	balance, err := provider.client.V1Balance.Retrieve(ctx, nil)
	if err != nil {
		return "", false, pkg_errors.BillingProviderUnavailableError{Cause: err}
	}
	if balance == nil || balance.Object != "balance" {
		return "", false, pkg_errors.BillingProviderUnavailableError{}
	}
	return account.ID, balance.Livemode, nil
}
