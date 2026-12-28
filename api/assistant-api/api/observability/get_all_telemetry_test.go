package observability_api

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/connectors"
	pkg_errors "github.com/rapidaai/pkg/errors"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	"github.com/rapidaai/protos"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func mustTelemetryQueryParts(t *testing.T, organizationID, projectID uint64) telemetryQueryParts {
	t.Helper()
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: projectID},
		authentication.Tenant{OrganizationID: organizationID, ProjectID: projectID},
		authentication.Proof{Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: strconv.FormatUint(projectID, 10)}},
		nil,
	)
	if err != nil {
		t.Fatalf("NewDirectPrincipal() error = %v", err)
	}
	parts, err := newTelemetryQueryParts(principal)
	if err != nil {
		t.Fatalf("newTelemetryQueryParts() error = %v", err)
	}
	return parts
}

func telemetryCriteria(key string, value string) *protos.Criteria {
	return &protos.Criteria{Key: key, Value: value}
}

func telemetryCriteriaWithLogic(key string, value string, logic string) *protos.Criteria {
	return &protos.Criteria{Key: key, Value: value, Logic: logic}
}

func TestTelemetryQueryPartsRetainsInvalidPrincipalError(t *testing.T) {
	for _, test := range []struct {
		name      string
		tenant    authentication.Tenant
		delegated bool
	}{
		{name: "unconstructed principal"},
		{name: "tenantless user"},
		{name: "projectless user", tenant: authentication.Tenant{OrganizationID: 7}},
		{name: "projectless delegated user", tenant: authentication.Tenant{OrganizationID: 7}, delegated: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var principal authentication.Principal
			var err error
			if test.name != "unconstructed principal" {
				subject := authentication.Identity{Type: authentication.IdentityUser, ID: 3}
				if test.delegated {
					principal, err = authentication.NewDelegatedPrincipal(subject, authentication.ServiceActor{ID: 9, Issuer: "workflow-api"}, test.tenant,
						authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "test-key"}}, nil)
				} else {
					principal, err = authentication.NewDirectPrincipal(subject, test.tenant,
						authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "session-3"}}, nil)
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			parts, err := newTelemetryQueryParts(principal)
			if !errors.As(err, new(pkg_errors.AuthenticationPrincipalInvalidError)) || !reflect.DeepEqual(parts, telemetryQueryParts{}) {
				t.Fatalf("projectless query parts=%+v error=%v", parts, err)
			}
		})
	}
}

func TestTelemetryQueryPartsRetainsDelegatedTenantScope(t *testing.T) {
	principal, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 3}, authentication.ServiceActor{ID: 9, Issuer: "workflow-api"}, authentication.Tenant{OrganizationID: 7, ProjectID: 11},
		authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "test-key"}}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	parts, err := newTelemetryQueryParts(principal)
	want := []interface{}{telemetryTermFilter("organizationId", uint64(7)), telemetryTermFilter("projectId", uint64(11))}
	if err != nil || !reflect.DeepEqual(parts.filter, want) {
		t.Fatalf("delegated tenant filters=%+v error=%v", parts.filter, err)
	}
}

func TestGetAllTelemetryRetainsAuthenticationAndDisabledSearchOrder(t *testing.T) {
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 3}, authentication.Tenant{OrganizationID: 7},
		authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "session-3"}}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, authenticated := range []bool{false, true} {
		for _, searchConfigured := range []bool{false, true} {
			ctx := context.Background()
			if authenticated {
				ctx, err = middleware_authentication.ContextWithPrincipal(ctx, principal)
				if err != nil {
					t.Fatal(err)
				}
			}
			api := &observabilityGrpcApi{}
			if searchConfigured {
				api.opensearch = connectors.NewOpenSearchConnector(nil, nil)
			}
			response, err := api.GetAllTelemetry(ctx, &protos.GetAllTelemetryRequest{})
			switch {
			case !authenticated:
				if response != nil || status.Code(err) != codes.Unauthenticated || status.Convert(err).Message() != "valid authentication is required" {
					t.Fatalf("missing principal response=%v error=%v", response, err)
				}
			case !searchConfigured:
				if err != nil || response.GetCode() != 200 || !response.GetSuccess() {
					t.Fatalf("disabled search no longer accepts a projectless principal: response=%v error=%v", response, err)
				}
			default:
				if err != nil || response.GetCode() != 401 || response.GetSuccess() || response.GetError().GetErrorCode() != 401 ||
					response.GetError().GetErrorMessage() != "unauthenticated request" || response.GetError().GetHumanMessage() != "Unauthenticated request, please try again with valid authentication." {
					t.Fatalf("project guard changed the legacy authentication envelope: response=%v error=%v", response, err)
				}
			}
		}
	}
}

func TestTelemetryExactStringFilterUsesKeywordFallback(t *testing.T) {
	got := telemetryExactStringFilter("context.traceId", "trace-abc-123")
	want := map[string]interface{}{
		"bool": map[string]interface{}{
			"should": []interface{}{
				telemetryTermFilter("context.traceId.keyword", "trace-abc-123"),
				telemetryTermFilter("context.traceId", "trace-abc-123"),
			},
			"minimum_should_match": 1,
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected exact string filter: got %#v want %#v", got, want)
	}
}

func TestTelemetryTraceIDFilterMatchesKnownTraceKeyVariants(t *testing.T) {
	got := telemetryTraceIDFilter("trace-abc-123")

	boolQuery, ok := got["bool"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected bool query, got %#v", got)
	}
	if boolQuery["minimum_should_match"] != 1 {
		t.Fatalf("minimum_should_match = %#v, want 1", boolQuery["minimum_should_match"])
	}

	should, ok := boolQuery["should"].([]interface{})
	if !ok {
		t.Fatalf("expected should list, got %#v", boolQuery["should"])
	}

	wantFields := []string{
		"context.traceId",
		"context.traceID",
		"context.trace_id",
	}
	if len(should) != len(wantFields) {
		t.Fatalf("trace filter count = %d, want %d", len(should), len(wantFields))
	}
	for index, field := range wantFields {
		if !reflect.DeepEqual(should[index], telemetryExactStringFilter(field, "trace-abc-123")) {
			t.Fatalf("trace filter[%d] = %#v, want exact filter for %s", index, should[index], field)
		}
	}
}

func TestTelemetrySearchFilterIncludesTraceIDMatching(t *testing.T) {
	got := telemetrySearchFilter("trace-abc-123")
	boolQuery, ok := got["bool"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected bool query, got %#v", got)
	}

	should, ok := boolQuery["should"].([]interface{})
	if !ok || len(should) != 2 {
		t.Fatalf("expected text and trace search branches, got %#v", boolQuery["should"])
	}
	if !reflect.DeepEqual(should[1], telemetryTraceIDFilter("trace-abc-123")) {
		t.Fatalf("search trace branch = %#v, want trace id filter", should[1])
	}
}

func TestTelemetryQueryPartsIgnoresEmptyCriteria(t *testing.T) {
	parts := mustTelemetryQueryParts(t, 1, 2)

	parts.applyCriteria([]*protos.Criteria{
		nil,
		telemetryCriteria("", "trace-abc-123"),
		telemetryCriteria("traceId", ""),
		telemetryCriteria("traceId", "   "),
		telemetryCriteria("   ", "trace-abc-123"),
		telemetryCriteria(" traceId ", " trace-abc-123 "),
	})

	if len(parts.filter) != 3 {
		t.Fatalf("filter count = %d, want 3", len(parts.filter))
	}
	if len(parts.must) != 0 {
		t.Fatalf("must count = %d, want 0", len(parts.must))
	}
	if len(parts.timeRange) != 0 {
		t.Fatalf("time range = %#v, want empty", parts.timeRange)
	}

	wantFilter := telemetryTraceIDFilter("trace-abc-123")
	if !reflect.DeepEqual(parts.filter[2], wantFilter) {
		t.Fatalf("trace filter = %#v, want %#v", parts.filter[2], wantFilter)
	}
}

func TestTelemetryQueryPartsSupportsCanonicalCriteriaKeys(t *testing.T) {
	parts := mustTelemetryQueryParts(t, 1, 2)

	parts.applyCriteria([]*protos.Criteria{
		telemetryCriteria("scope", "message"),
		telemetryCriteria("messageId", "message-1"),
		telemetryCriteria("messageRole", "user"),
		telemetryCriteria("assistantConversationId", "conversation-1"),
		telemetryCriteria("assistantId", "assistant-1"),
		telemetryCriteria("traceId", "trace-1"),
	})

	wantFilters := []interface{}{
		telemetryTermFilter("organizationId", uint64(1)),
		telemetryTermFilter("projectId", uint64(2)),
		telemetryExactStringFilter("scope", "message"),
		telemetryExactStringFilter("scopeAttributes.messageId", "message-1"),
		telemetryExactStringFilter("scopeAttributes.messageRole", "user"),
		telemetryExactStringFilter("scopeAttributes.assistantConversationId", "conversation-1"),
		telemetryExactStringFilter("scopeAttributes.assistantId", "assistant-1"),
		telemetryTraceIDFilter("trace-1"),
	}

	if !reflect.DeepEqual(parts.filter, wantFilters) {
		t.Fatalf("filters = %#v, want %#v", parts.filter, wantFilters)
	}
}

func TestTelemetryQueryPartsSupportsMultipleComponents(t *testing.T) {
	parts := mustTelemetryQueryParts(t, 1, 2)

	parts.applyCriteria([]*protos.Criteria{
		telemetryCriteria("component", "stt, tts"),
	})

	wantFilter := map[string]interface{}{
		"bool": map[string]interface{}{
			"should": []interface{}{
				telemetryExactStringFilter("component", "stt"),
				telemetryExactStringFilter("component", "tts"),
			},
			"minimum_should_match": 1,
		},
	}
	if !reflect.DeepEqual(parts.filter[2], wantFilter) {
		t.Fatalf("component filter = %#v, want %#v", parts.filter[2], wantFilter)
	}
}

func TestTelemetryQueryPartsPreservesSingleComponent(t *testing.T) {
	parts := mustTelemetryQueryParts(t, 1, 2)

	parts.applyCriteria([]*protos.Criteria{
		telemetryCriteria("component", "stt"),
	})

	wantFilter := telemetryExactStringFilter("component", "stt")
	if !reflect.DeepEqual(parts.filter[2], wantFilter) {
		t.Fatalf("component filter = %#v, want %#v", parts.filter[2], wantFilter)
	}
}

func TestTelemetryQueryPartsSupportsTimestampLogic(t *testing.T) {
	parts := mustTelemetryQueryParts(t, 1, 2)

	parts.applyCriteria([]*protos.Criteria{
		telemetryCriteriaWithLogic("timestamp", "2026-06-04T03:10:00Z", ">="),
		telemetryCriteriaWithLogic("timestamp", "2026-06-04T03:20:00Z", "<="),
	})

	wantRange := map[string]interface{}{
		"gte": "2026-06-04T03:10:00Z",
		"lte": "2026-06-04T03:20:00Z",
	}

	if !reflect.DeepEqual(parts.timeRange, wantRange) {
		t.Fatalf("time range = %#v, want %#v", parts.timeRange, wantRange)
	}
}
