package billing_stripe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/stripe/stripe-go/v83"

	pkg_errors "github.com/rapidaai/pkg/errors"
)

const stripeTestSecretKey = "sk_test_adapter_private"

type stripeTestTransport func(*http.Request) (*http.Response, error)

func (transport stripeTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func stripeTestProvider(transport stripeTestTransport) *provider {
	adapter := NewProvider(stripeTestSecretKey).(*provider)
	backend := stripe.GetBackendWithConfig(stripe.APIBackend, &stripe.BackendConfig{
		HTTPClient: &http.Client{Transport: transport}, MaxNetworkRetries: stripe.Int64(0),
		LeveledLogger: &stripe.LeveledLogger{Level: stripe.LevelNull},
	})
	adapter.client = stripe.NewClient(stripeTestSecretKey, stripe.WithBackends(&stripe.Backends{API: backend}))
	return adapter
}

func stripeTestResponse(request *http.Request, code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: request}
}

func TestStripeIdentityReturnsRemoteModeWithOneCredential(t *testing.T) {
	for _, livemode := range []bool{false, true} {
		t.Run(fmt.Sprint(livemode), func(t *testing.T) {
			var requests []string
			adapter := stripeTestProvider(func(request *http.Request) (*http.Response, error) {
				requests = append(requests, request.Method+" "+request.URL.Path)
				if request.Method != http.MethodGet || request.Header.Get("Authorization") != "Bearer "+stripeTestSecretKey || request.Header.Get("Stripe-Version") != stripe.APIVersion || request.Header.Get("Stripe-Account") != "" {
					t.Fatal("identity lookup changed credential, API pin or merchant scope")
				}
				switch request.URL.Path {
				case "/v1/account":
					return stripeTestResponse(request, 200, `{"object":"account","id":"acct_deployment"}`), nil
				case "/v1/balance":
					return stripeTestResponse(request, 200, fmt.Sprintf(`{"object":"balance","livemode":%t}`, livemode)), nil
				default:
					t.Fatalf("unexpected provider request %s", request.URL.Path)
					return nil, errors.New("unexpected request")
				}
			})
			accountID, actualMode, err := adapter.Identity(context.Background())
			if err != nil || accountID != "acct_deployment" || actualMode != livemode {
				t.Fatalf("identity=%q mode=%t error=%v", accountID, actualMode, err)
			}
			if !reflect.DeepEqual(requests, []string{"GET /v1/account", "GET /v1/balance"}) {
				t.Fatalf("identity requests=%v", requests)
			}
		})
	}
}

func TestStripeIdentityRejectsMalformedIdentity(t *testing.T) {
	for _, test := range []struct {
		name, account, balance string
		calls                  int
	}{
		{"missing account", `{}`, `{"object":"balance","livemode":false}`, 1},
		{"wrong account kind", `{"id":"cus_customer"}`, `{"object":"balance","livemode":false}`, 1},
		{"empty account suffix", `{"id":"acct_"}`, `{"object":"balance","livemode":false}`, 1},
		{"long account", fmt.Sprintf(`{"id":"acct_%s"}`, strings.Repeat("a", 251)), `{"object":"balance","livemode":false}`, 1},
		{"missing balance object", `{"object":"account","id":"acct_deployment"}`, `{}`, 2},
		{"wrong balance object", `{"object":"account","id":"acct_deployment"}`, `{"object":"customer","livemode":false}`, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			adapter := stripeTestProvider(func(request *http.Request) (*http.Response, error) {
				calls++
				if request.URL.Path == "/v1/account" {
					return stripeTestResponse(request, 200, test.account), nil
				}
				return stripeTestResponse(request, 200, test.balance), nil
			})
			accountID, livemode, err := adapter.Identity(context.Background())
			if err == nil || accountID != "" || livemode || calls != test.calls {
				t.Fatalf("unverified identity=%q mode=%t calls=%d error=%v", accountID, livemode, calls, err)
			}
			if !errors.As(err, new(pkg_errors.BillingProviderUnavailableError)) {
				t.Fatalf("malformed response lost its safe classification: %v", err)
			}
		})
	}
}

func TestStripeIdentityProviderFailuresAreSafeAndDoNotRetry(t *testing.T) {
	for _, path := range []string{"/v1/account", "/v1/balance"} {
		t.Run(path, func(t *testing.T) {
			calls := 0
			adapter := stripeTestProvider(func(request *http.Request) (*http.Response, error) {
				calls++
				if request.URL.Path == path {
					return stripeTestResponse(request, 503, fmt.Sprintf(`{"error":{"type":"api_error","message":"private provider details %s"}}`, stripeTestSecretKey)), nil
				}
				return stripeTestResponse(request, 200, `{"object":"account","id":"acct_deployment"}`), nil
			})
			accountID, _, err := adapter.Identity(context.Background())
			var unavailable pkg_errors.BillingProviderUnavailableError
			if accountID != "" || !errors.As(err, &unavailable) || unavailable.Cause == nil || err.Error() != pkg_errors.BillingProviderUnavailable.Error {
				t.Fatalf("provider failure=%v", err)
			}
			if strings.Contains(err.Error(), "private provider") || strings.Contains(err.Error(), stripeTestSecretKey) {
				t.Fatal("provider failure exposed private diagnostics")
			}
			wantCalls := 1
			if path == "/v1/balance" {
				wantCalls = 2
			}
			if calls != wantCalls {
				t.Fatalf("provider error retried %d requests, want %d", calls, wantCalls)
			}
		})
	}
}

func TestStripeIdentityPreservesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	adapter := stripeTestProvider(func(request *http.Request) (*http.Response, error) {
		calls++
		if request.URL.Path == "/v1/account" {
			return stripeTestResponse(request, 200, `{"object":"account","id":"acct_deployment"}`), nil
		}
		cancel()
		return nil, request.Context().Err()
	})
	accountID, _, err := adapter.Identity(ctx)
	var unavailable pkg_errors.BillingProviderUnavailableError
	if accountID != "" || !errors.Is(err, context.Canceled) || !errors.As(err, &unavailable) || calls != 2 {
		t.Fatalf("cancellation identity=%q calls=%d error=%v", accountID, calls, err)
	}
	if err.Error() != pkg_errors.BillingProviderUnavailable.Error {
		t.Fatal("cancellation changed the safe provider error")
	}
}
