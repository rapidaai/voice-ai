package web_api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stripe/stripe-go/v83"
	"github.com/stripe/stripe-go/v83/webhook"

	web_config "github.com/rapidaai/api/web-api/config"
	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	app_config "github.com/rapidaai/config"
	"github.com/rapidaai/pkg/commons"
	pkg_errors "github.com/rapidaai/pkg/errors"
	gorm_model "github.com/rapidaai/pkg/models/gorm"
	"github.com/rapidaai/protos"
)

const billingWebhookTestSecret = "whsec_controller_private"

type billingWebhookTestBody struct{ read bool }

func (body *billingWebhookTestBody) Read([]byte) (int, error) {
	body.read = true
	return 0, os.ErrDeadlineExceeded
}

func (body *billingWebhookTestBody) Close() error { return nil }

type billingWebhookTestProvider struct {
	identityCalls int
	err           error
	accountID     string
	livemode      bool
	ctx           context.Context
	calls         *[]string
}

func (provider *billingWebhookTestProvider) Identity(ctx context.Context) (string, bool, error) {
	provider.identityCalls++
	provider.ctx = ctx
	*provider.calls = append(*provider.calls, "identity")
	return provider.accountID, provider.livemode, provider.err
}

type billingWebhookTestService struct {
	binding, createdBinding                  *internal_entity.BillingProviderBinding
	getErr, createErr, recordErr             error
	getCalls, createCalls, recordCalls       int
	inserted                                 bool
	actorID, bindingID                       uint64
	event                                    internal_entity.BillingWebhookEvent
	ctx, getCtx, createCtx                   context.Context
	calls                                    *[]string
	createProvider, createAccount, createEnv string
	createMode                               bool
}

func (service *billingWebhookTestService) GetProviderBinding(ctx context.Context) (*internal_entity.BillingProviderBinding, error) {
	service.getCalls++
	service.getCtx = ctx
	*service.calls = append(*service.calls, "get")
	return service.binding, service.getErr
}

func (service *billingWebhookTestService) CreateProviderBinding(ctx context.Context, provider, accountID, environment string, livemode bool, serviceID uint64) (*internal_entity.BillingProviderBinding, error) {
	service.createCalls++
	service.createCtx, service.actorID = ctx, serviceID
	service.createProvider, service.createAccount, service.createEnv, service.createMode = provider, accountID, environment, livemode
	*service.calls = append(*service.calls, "create")
	return service.createdBinding, service.createErr
}

func (service *billingWebhookTestService) RecordWebhook(ctx context.Context, bindingID uint64, eventID, eventType, objectID string, created time.Time, serviceID uint64) (bool, error) {
	service.recordCalls++
	service.ctx, service.actorID, service.bindingID = ctx, serviceID, bindingID
	service.event = internal_entity.BillingWebhookEvent{ProviderEventID: eventID, Type: eventType, ProviderObjectID: objectID, Created: gorm_model.TimeWrapper(created)}
	*service.calls = append(*service.calls, "record")
	return service.inserted, service.recordErr
}

func newBillingWebhookTest(t *testing.T) (*BillingWebhook, *billingWebhookTestProvider, *billingWebhookTestService) {
	t.Helper()
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	provider := &billingWebhookTestProvider{accountID: "acct_deployment", calls: &calls}
	binding := internal_entity.BillingProviderBinding{ID: 1, Provider: "stripe", ProviderAccountID: "acct_deployment", Environment: "development"}
	service := &billingWebhookTestService{inserted: true, binding: &binding, createdBinding: &binding, calls: &calls}
	controller := &BillingWebhook{
		cfg: &web_config.WebAppConfig{
			AppConfig: app_config.AppConfig{ServiceID: 9001, Env: "development"},
			BillingConfig: &web_config.BillingConfig{Provider: "stripe", Stripe: &web_config.StripeBillingConfig{
				SecretKey: "sk_test_controller_private", WebhookSecret: billingWebhookTestSecret, APIVersion: stripe.APIVersion,
			}},
		}, logger: logger, provider: provider, service: service,
	}
	return controller, provider, service
}

func TestBillingWebhookResolvesBindingForVerifiedEvents(t *testing.T) {
	for _, missing := range []bool{false, true} {
		controller, provider, service := newBillingWebhookTest(t)
		if missing {
			service.binding, service.getErr = nil, pkg_errors.BillingNotFoundError{}
		}
		payload := billingWebhookTestEvent(t, nil)
		signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: billingWebhookTestSecret})
		request := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook/", bytes.NewReader(payload))
		request.Header.Set("Stripe-Signature", signed.Header)
		marker := &struct{}{}
		request = request.WithContext(context.WithValue(request.Context(), marker, "webhook"))
		writer := httptest.NewRecorder()
		serveBillingWebhookTest(controller, request, writer)
		wantCalls := []string{"get", "identity", "record"}
		if missing {
			wantCalls = []string{"get", "identity", "create", "record"}
		}
		if writer.Code != http.StatusNoContent || !reflect.DeepEqual(*service.calls, wantCalls) || service.recordCalls != 1 || service.bindingID != 1 {
			t.Fatalf("missing=%t status=%d calls=%v", missing, writer.Code, *service.calls)
		}
		for _, ctx := range []context.Context{service.getCtx, provider.ctx, service.ctx} {
			deadline, bounded := ctx.Deadline()
			if ctx != service.ctx || !bounded || time.Until(deadline) > 10*time.Second || ctx.Value(marker) != "webhook" || !errors.Is(ctx.Err(), context.Canceled) {
				t.Fatal("binding resolution and receipt did not share the bounded request context")
			}
		}
		if missing && (service.createCtx != service.ctx || service.actorID != 9001 || service.createProvider != "stripe" || service.createAccount != "acct_deployment" || service.createEnv != "development" || service.createMode) {
			t.Fatal("binding creation lost verified provenance, actor or request context")
		}
	}
}

func TestBillingWebhookRejectsBindingFailuresBeforeRecording(t *testing.T) {
	for _, name := range []string{"binding read failure", "provider failure", "create failure"} {
		t.Run(name, func(t *testing.T) {
			controller, provider, service := newBillingWebhookTest(t)
			wantIdentity, wantCreate := 0, 0
			switch name {
			case "binding read failure":
				service.getErr = pkg_errors.BillingProviderUnavailableError{Cause: errors.New("private database details")}
			case "provider failure":
				provider.err, wantIdentity = errors.New("private provider details"), 1
			case "create failure":
				service.binding, service.getErr = nil, pkg_errors.BillingNotFoundError{}
				service.createErr, wantIdentity, wantCreate = errors.New("private insert details"), 1, 1
			}
			payload := billingWebhookTestEvent(t, nil)
			signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: billingWebhookTestSecret})
			request := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook/", bytes.NewReader(payload))
			request.Header.Set("Stripe-Signature", signed.Header)
			writer := httptest.NewRecorder()
			serveBillingWebhookTest(controller, request, writer)
			if writer.Code != http.StatusServiceUnavailable || service.recordCalls != 0 || provider.identityCalls != wantIdentity || service.createCalls != wantCreate {
				t.Fatalf("status=%d identity=%d create=%d records=%d", writer.Code, provider.identityCalls, service.createCalls, service.recordCalls)
			}
			if strings.Contains(writer.Body.String(), "private") {
				t.Fatal("failure exposed provider or database details")
			}
		})
	}
}

func TestBillingWebhookRejectsUnavailableConfigurationBeforeReading(t *testing.T) {
	for _, name := range []string{"omitted", "missing Stripe config", "missing webhook secret", "blank webhook secret", "missing provider", "invalid actor", "overflow actor"} {
		t.Run(name, func(t *testing.T) {
			controller, provider, service := newBillingWebhookTest(t)
			switch name {
			case "omitted":
				controller.cfg.BillingConfig = nil
			case "missing Stripe config":
				controller.cfg.BillingConfig.Stripe = nil
			case "missing webhook secret":
				controller.cfg.BillingConfig.Stripe.WebhookSecret = ""
			case "blank webhook secret":
				controller.cfg.BillingConfig.Stripe.WebhookSecret = " "
			case "missing provider":
				controller.provider = nil
			case "invalid actor":
				controller.cfg.ServiceID = 0
			case "overflow actor":
				controller.cfg.ServiceID = math.MaxInt64 + 1
			}
			writer := httptest.NewRecorder()
			body := &billingWebhookTestBody{}
			request := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook/", nil)
			request.Body = body
			serveBillingWebhookTest(controller, request, writer)
			if writer.Code != http.StatusServiceUnavailable || body.read || service.getCalls != 0 || service.createCalls != 0 || service.recordCalls != 0 || provider.identityCalls != 0 {
				t.Fatal("unavailable billing configuration caused external work")
			}
		})
	}
}

func TestBillingWebhookComparesProviderModeAndRetriesWithoutRestart(t *testing.T) {
	for _, live := range []bool{false, true} {
		controller, provider, service := newBillingWebhookTest(t)
		service.binding, service.getErr = nil, pkg_errors.BillingNotFoundError{}
		controller.cfg.BillingConfig.Stripe.Livemode, provider.livemode = live, !live
		payload := billingWebhookTestEvent(t, func(event map[string]any) { event["livemode"] = live })
		signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: billingWebhookTestSecret})
		for _, retry := range []bool{false, true} {
			if retry {
				provider.livemode, service.createdBinding.Livemode = live, live
			}
			request := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook/", bytes.NewReader(payload))
			request.Header.Set("Stripe-Signature", signed.Header)
			writer := httptest.NewRecorder()
			serveBillingWebhookTest(controller, request, writer)
			if !retry && (writer.Code != http.StatusServiceUnavailable || service.createCalls != 0 || service.recordCalls != 0) {
				t.Fatal("wrong provider mode reached persistence")
			}
			if retry && (writer.Code != http.StatusNoContent || service.createCalls != 1 || service.recordCalls != 1 || service.createMode != live) {
				t.Fatal("matching provider mode did not recover on a later request")
			}
		}
	}
}

func TestBillingWebhookComparesStoredAndWinningBindings(t *testing.T) {
	for _, firstBinding := range []bool{false, true} {
		for _, name := range []string{"matching", "nil", "wrong singleton", "wrong provider", "wrong account", "wrong environment", "wrong mode"} {
			controller, _, service := newBillingWebhookTest(t)
			binding := *service.binding
			switch name {
			case "wrong singleton":
				binding.ID = 2
			case "wrong provider":
				binding.Provider = "razorpay"
			case "wrong account":
				binding.ProviderAccountID = "acct_winner"
			case "wrong environment":
				binding.Environment = "production"
			case "wrong mode":
				binding.Livemode = true
			}
			service.binding, service.createdBinding = &binding, &binding
			if name == "nil" {
				service.binding, service.createdBinding = nil, nil
			}
			if firstBinding {
				service.binding, service.getErr = nil, pkg_errors.BillingNotFoundError{}
			}
			payload := billingWebhookTestEvent(t, nil)
			signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: billingWebhookTestSecret})
			request := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook/", bytes.NewReader(payload))
			request.Header.Set("Stripe-Signature", signed.Header)
			writer := httptest.NewRecorder()
			serveBillingWebhookTest(controller, request, writer)
			if name == "matching" {
				if writer.Code != http.StatusNoContent || service.recordCalls != 1 {
					t.Fatalf("matching provenance status=%d", writer.Code)
				}
			} else if writer.Code != http.StatusServiceUnavailable || service.recordCalls != 0 {
				t.Fatalf("unverified provenance status=%d records=%d", writer.Code, service.recordCalls)
			}
			if (service.createCalls == 1) != firstBinding {
				t.Fatal("existing binding was replaced")
			}
		}
	}
}

func billingWebhookTestEvent(t *testing.T, mutate func(map[string]any)) []byte {
	t.Helper()
	event := map[string]any{
		"id": "evt_verified", "object": "event", "type": "customer.updated", "api_version": stripe.APIVersion,
		"livemode": false, "created": int64(1735689600),
		"data": map[string]any{"object": map[string]any{"id": "cus_verified", "email": "private@example.com", "metadata": map[string]any{"private": "private-payload-marker"}}},
	}
	if mutate != nil {
		mutate(event)
	}
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func serveBillingWebhookTest(controller *BillingWebhook, request *http.Request, writer *httptest.ResponseRecorder) {
	engine := gin.New()
	engine.POST("/v1/billing/:provider/webhook/", controller.Receive)
	engine.ServeHTTP(writer, request)
}

func TestBillingWebhookAcknowledgement(t *testing.T) {
	for _, name := range []string{"insert", "duplicate", "database failure", "invalid signature", "empty body", "oversized body", "unavailable", "omitted billing", "unsupported event", "parent deadline"} {
		t.Run(name, func(t *testing.T) {
			controller, provider, service := newBillingWebhookTest(t)
			payload := billingWebhookTestEvent(t, nil)
			wantStatus, wantRecords := http.StatusNoContent, 1
			switch name {
			case "duplicate":
				service.inserted = false
			case "database failure":
				service.recordErr, wantStatus = errors.New("sensitive database connection details"), http.StatusServiceUnavailable
			case "empty body":
				payload, wantStatus, wantRecords = nil, http.StatusBadRequest, 0
			case "oversized body":
				payload = billingWebhookTestEvent(t, func(event map[string]any) {
					event["data"] = map[string]any{"object": map[string]any{"id": "cus_verified", "padding": strings.Repeat("x", 1<<20)}}
				})
				wantStatus, wantRecords = http.StatusBadRequest, 0
			case "unavailable":
				controller.provider, wantStatus, wantRecords = nil, http.StatusServiceUnavailable, 0
			case "omitted billing":
				controller.cfg.BillingConfig, wantStatus, wantRecords = nil, http.StatusServiceUnavailable, 0
			case "unsupported event":
				payload, wantRecords = billingWebhookTestEvent(t, func(event map[string]any) { event["type"] = "unrelated.updated" }), 0
			}
			signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: billingWebhookTestSecret})
			if name == "invalid signature" {
				signed.Header, wantStatus, wantRecords = "invalid", http.StatusBadRequest, 0
			}
			request := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook/", bytes.NewReader(payload))
			request.Header.Set("Stripe-Signature", signed.Header)
			requestMarker := &struct{}{}
			ctx := context.WithValue(request.Context(), requestMarker, "request")
			var parentDeadline time.Time
			if name == "parent deadline" {
				parentDeadline = time.Now().Add(time.Second)
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, parentDeadline)
				defer cancel()
			}
			request = request.WithContext(ctx)
			response := httptest.NewRecorder()
			serveBillingWebhookTest(controller, request, response)
			if response.Code != wantStatus || service.recordCalls != wantRecords || provider.identityCalls != wantRecords || service.getCalls != wantRecords {
				t.Fatalf("status=%d records=%d body=%s", response.Code, service.recordCalls, response.Body.String())
			}
			if strings.Contains(response.Body.String(), "sensitive") {
				t.Fatal("response exposed database details")
			}
			if wantRecords > 0 {
				wantEvent := internal_entity.BillingWebhookEvent{ProviderEventID: "evt_verified", Type: "customer.updated", ProviderObjectID: "cus_verified", Created: gorm_model.TimeWrapper(time.Unix(1735689600, 0).UTC())}
				if service.actorID != 9001 || service.bindingID != 1 || !reflect.DeepEqual(service.event, wantEvent) || service.ctx.Value(requestMarker) != "request" {
					t.Fatal("receipt identity or request context changed")
				}
				deadline, ok := service.ctx.Deadline()
				if !ok || time.Until(deadline) > 10*time.Second || !errors.Is(service.ctx.Err(), context.Canceled) {
					t.Fatal("receipt context was not bounded and released")
				}
				if !parentDeadline.IsZero() && !deadline.Equal(parentDeadline) {
					t.Fatal("receipt storage extended the parent's remaining deadline")
				}
			}
		})
	}
}

func TestBillingWebhookRejectsProviderPathsBeforeReadingBodies(t *testing.T) {
	for _, test := range []struct{ selected, requested string }{{"stripe", "razorpay"}, {"stripe", "unknown"}, {"stripe", "Stripe"}, {"razorpay", "stripe"}, {"", "stripe"}} {
		controller, provider, service := newBillingWebhookTest(t)
		controller.cfg.BillingConfig.Provider = test.selected
		writer := httptest.NewRecorder()
		body := &billingWebhookTestBody{}
		request := httptest.NewRequest(http.MethodPost, "/v1/billing/"+test.requested+"/webhook/", nil)
		request.Body = body
		serveBillingWebhookTest(controller, request, writer)
		if writer.Code != http.StatusBadRequest || body.read || provider.identityCalls != 0 || service.getCalls != 0 || service.recordCalls != 0 {
			t.Fatalf("selected=%q requested=%q status=%d read=%t", test.selected, test.requested, writer.Code, body.read)
		}
	}
}

func TestBillingWebhookRecordsOnlyVerifiedIdentity(t *testing.T) {
	payload := billingWebhookTestEvent(t, nil)
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: billingWebhookTestSecret})
	for _, signature := range []string{signed.Header, strings.Replace(signed.Header, ",v1=", ",v1=0000,v1=", 1)} {
		controller, provider, service := newBillingWebhookTest(t)
		request := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook/", bytes.NewReader(payload))
		request.Header.Set("Stripe-Signature", signature)
		writer := httptest.NewRecorder()
		serveBillingWebhookTest(controller, request, writer)
		want := internal_entity.BillingWebhookEvent{ProviderEventID: "evt_verified", Type: "customer.updated", ProviderObjectID: "cus_verified", Created: gorm_model.TimeWrapper(time.Unix(1735689600, 0).UTC())}
		if writer.Code != http.StatusNoContent || writer.Body.Len() != 0 || service.recordCalls != 1 || !reflect.DeepEqual(service.event, want) || provider.identityCalls != 1 {
			t.Fatalf("receipt=%+v status=%d body=%s", service.event, writer.Code, writer.Body.String())
		}
	}
}

func TestBillingWebhookRejectsInvalidSignatureTimes(t *testing.T) {
	payload := billingWebhookTestEvent(t, nil)
	for _, test := range []struct {
		name         string
		offset       time.Duration
		secret       string
		changeHeader func(string) string
	}{
		{"wrong signing secret", 0, "whsec_other", nil},
		{"expired timestamp", -2 * webhook.DefaultTolerance, billingWebhookTestSecret, nil},
		{"future timestamp", 2 * webhook.DefaultTolerance, billingWebhookTestSecret, nil},
		{"missing signature", 0, billingWebhookTestSecret, func(string) string { return "" }},
		{"repeated timestamp", 0, billingWebhookTestSecret, func(header string) string { return header + "," + strings.Split(header, ",")[0] }},
		{"invalid timestamp", 0, billingWebhookTestSecret, func(header string) string { return "t=invalid," + strings.Split(header, ",")[1] }},
		{"missing timestamp", 0, billingWebhookTestSecret, func(header string) string { return strings.Split(header, ",")[1] }},
	} {
		t.Run(test.name, func(t *testing.T) {
			controller, _, service := newBillingWebhookTest(t)
			signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: test.secret, Timestamp: time.Now().Add(test.offset)})
			if test.changeHeader != nil {
				signed.Header = test.changeHeader(signed.Header)
			}
			request := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook/", bytes.NewReader(payload))
			request.Header.Set("Stripe-Signature", signed.Header)
			writer := httptest.NewRecorder()
			serveBillingWebhookTest(controller, request, writer)
			var failure struct {
				Data *protos.Error `json:"data"`
			}
			if err := json.Unmarshal(writer.Body.Bytes(), &failure); err != nil {
				t.Fatal(err)
			}
			if writer.Code != http.StatusBadRequest || len(*service.calls) != 0 || service.recordCalls != 0 || failure.Data == nil || failure.Data.ErrorCode != uint64(pkg_errors.BillingInvalidWebhook.Code) {
				t.Fatalf("invalid signature status=%d records=%d body=%s", writer.Code, service.recordCalls, writer.Body.String())
			}
		})
	}
}

func TestBillingWebhookRejectsUntrustedEnvelopeFields(t *testing.T) {
	_, releaseTrain, _ := strings.Cut(stripe.APIVersion, ".")
	for _, test := range []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"wrong mode", func(event map[string]any) { event["livemode"] = true }},
		{"wrong API version", func(event map[string]any) { event["api_version"] = "2020-08-27" }},
		{"same train different API date", func(event map[string]any) { event["api_version"] = "2020-01-01." + releaseTrain }},
		{"Connect account", func(event map[string]any) { event["account"] = "acct_other" }},
		{"delegated context", func(event map[string]any) { event["context"] = "acct_other" }},
		{"wrong envelope object", func(event map[string]any) { event["object"] = "customer" }},
		{"missing data", func(event map[string]any) { delete(event, "data") }},
		{"missing object", func(event map[string]any) { event["data"] = map[string]any{} }},
		{"null object", func(event map[string]any) { event["data"] = map[string]any{"object": nil} }},
		{"wrong object shape", func(event map[string]any) { event["data"] = map[string]any{"object": "customer"} }},
		{"missing object ID", func(event map[string]any) {
			event["data"] = map[string]any{"object": map[string]any{"email": "private@example.com"}}
		}},
		{"padded object ID", func(event map[string]any) { event["data"] = map[string]any{"object": map[string]any{"id": " cus_bad"}} }},
		{"long object ID", func(event map[string]any) {
			event["data"] = map[string]any{"object": map[string]any{"id": strings.Repeat("c", 256)}}
		}},
		{"missing event ID", func(event map[string]any) { delete(event, "id") }},
		{"padded event ID", func(event map[string]any) { event["id"] = "evt_bad " }},
		{"long event ID", func(event map[string]any) { event["id"] = strings.Repeat("e", 256) }},
		{"missing type", func(event map[string]any) { delete(event, "type") }},
		{"long type", func(event map[string]any) { event["type"] = strings.Repeat("t", 256) }},
		{"missing creation time", func(event map[string]any) { delete(event, "created") }},
		{"negative creation time", func(event map[string]any) { event["created"] = -1 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			controller, _, service := newBillingWebhookTest(t)
			payload := billingWebhookTestEvent(t, test.mutate)
			signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: billingWebhookTestSecret})
			request := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook/", bytes.NewReader(payload))
			request.Header.Set("Stripe-Signature", signed.Header)
			writer := httptest.NewRecorder()
			serveBillingWebhookTest(controller, request, writer)
			var failure struct {
				Data *protos.Error `json:"data"`
			}
			if err := json.Unmarshal(writer.Body.Bytes(), &failure); err != nil {
				t.Fatal(err)
			}
			if writer.Code != http.StatusBadRequest || len(*service.calls) != 0 || service.recordCalls != 0 || failure.Data == nil || failure.Data.ErrorCode != uint64(pkg_errors.BillingInvalidWebhook.Code) {
				t.Fatalf("invalid envelope status=%d records=%d body=%s", writer.Code, service.recordCalls, writer.Body.String())
			}
			for _, private := range []string{"private@example.com", "private-payload-marker", billingWebhookTestSecret} {
				if strings.Contains(writer.Body.String(), private) {
					t.Fatal("webhook error exposed payload or credentials")
				}
			}
		})
	}
}

func TestBillingWebhookRejectsTamperedAndMalformedBodies(t *testing.T) {
	payload := billingWebhookTestEvent(t, nil)
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: payload, Secret: billingWebhookTestSecret})
	tampered := []byte(strings.Replace(string(payload), "cus_verified", "cus_other", 1))
	malformed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: []byte("{"), Secret: billingWebhookTestSecret})
	for _, test := range []struct {
		payload   []byte
		signature string
	}{{tampered, signed.Header}, {malformed.Payload, malformed.Header}} {
		controller, _, service := newBillingWebhookTest(t)
		request := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook/", bytes.NewReader(test.payload))
		request.Header.Set("Stripe-Signature", test.signature)
		writer := httptest.NewRecorder()
		serveBillingWebhookTest(controller, request, writer)
		if writer.Code != http.StatusBadRequest || len(*service.calls) != 0 || service.recordCalls != 0 {
			t.Fatalf("untrusted body status=%d writes=%d", writer.Code, service.recordCalls)
		}
	}
}

func TestBillingWebhookBodyReadFailure(t *testing.T) {
	controller, provider, service := newBillingWebhookTest(t)
	writer := httptest.NewRecorder()
	body := &billingWebhookTestBody{}
	request := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook/", nil)
	request.Body = body
	serveBillingWebhookTest(controller, request, writer)
	var failure struct {
		Data *protos.Error `json:"data"`
	}
	if err := json.Unmarshal(writer.Body.Bytes(), &failure); err != nil {
		t.Fatal(err)
	}
	if writer.Code != http.StatusBadRequest || !body.read || len(*service.calls) != 0 || provider.identityCalls != 0 || failure.Data == nil || failure.Data.ErrorCode != uint64(pkg_errors.BillingInvalidWebhookBody.Code) {
		t.Fatalf("body read failure status=%d calls=%v body=%s", writer.Code, *service.calls, writer.Body.String())
	}
}

func TestBillingWebhookUnavailableDoesNotReadBody(t *testing.T) {
	controller, provider, service := newBillingWebhookTest(t)
	controller.cfg.BillingConfig = nil
	writer := httptest.NewRecorder()
	body := &billingWebhookTestBody{}
	request := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook/", nil)
	request.Body = body
	serveBillingWebhookTest(controller, request, writer)
	if writer.Code != http.StatusServiceUnavailable || body.read || provider.identityCalls != 0 || len(*service.calls) != 0 {
		t.Fatal("unavailable intake attempted verification or storage")
	}
}

func TestBillingWebhookConstructorSelectsConfiguredProvider(t *testing.T) {
	controller := NewBillingWebhook(&web_config.WebAppConfig{}, nil, nil)
	if controller.provider != nil {
		t.Fatal("omitted billing configuration initialized a provider")
	}
	for _, selected := range []string{"", "stripe", "razorpay"} {
		cfg := &web_config.WebAppConfig{BillingConfig: &web_config.BillingConfig{Provider: selected, Stripe: &web_config.StripeBillingConfig{}, Razorpay: &web_config.RazorpayBillingConfig{}}}
		controller := NewBillingWebhook(cfg, nil, nil)
		if (controller.provider != nil) != (selected == "stripe") {
			t.Fatalf("unexpected provider for %q", selected)
		}
	}
}
