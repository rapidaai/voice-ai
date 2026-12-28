package web_api

import (
	"context"
	"errors"
	"testing"
	"time"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_productusage_service "github.com/rapidaai/api/web-api/internal/service/productusage"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/connectors"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	"github.com/rapidaai/pkg/types"
	"github.com/rapidaai/protos"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type failingProductUsageService struct{ summaryError error }

func (service failingProductUsageService) GetOrganizationUsageSummary(context.Context, uint64, uint64, string, string, time.Time, time.Time) ([]*internal_entity.UsageTotal, error) {
	if service.summaryError != nil {
		return nil, service.summaryError
	}
	return nil, errors.New("private database failure")
}

func (failingProductUsageService) GetDashboardUsage(context.Context, authentication.Principal, time.Time, time.Time) (*protos.DashboardUsageSection, error) {
	return nil, errors.New("dashboard usage failed")
}

func (failingProductUsageService) CreateProductUsage(context.Context, authentication.Principal, *protos.CreateProductUsageRequest) (*internal_entity.ProductUsage, error) {
	return nil, errors.New("database unavailable")
}

func (failingProductUsageService) GetProductUsages(context.Context, authentication.Principal, string, []*protos.Criteria, *protos.Paginate) (int64, []*internal_entity.ProductUsage, error) {
	return 0, nil, errors.New("database unavailable")
}

func (failingProductUsageService) GetOrganizationUsages(context.Context, authentication.Principal, []*protos.Criteria, *protos.Paginate) (int64, []*internal_entity.ProductUsage, error) {
	return 0, nil, errors.New("database unavailable")
}

type productUsageAPITestPostgres struct {
	db *gorm.DB
}

func (connector *productUsageAPITestPostgres) Connect(context.Context) error { return nil }
func (connector *productUsageAPITestPostgres) Name() string                  { return "product-usage-api-test" }
func (connector *productUsageAPITestPostgres) IsConnected(context.Context) bool {
	return true
}
func (connector *productUsageAPITestPostgres) Disconnect(context.Context) error { return nil }
func (connector *productUsageAPITestPostgres) Query(ctx context.Context, query string, destination interface{}) error {
	return connector.DB(ctx).Raw(query).Scan(destination).Error
}
func (connector *productUsageAPITestPostgres) DB(ctx context.Context) *gorm.DB {
	if transaction, ok := connectors.PostgresTxFromContext(ctx); ok {
		return transaction.WithContext(ctx)
	}
	return connector.db.WithContext(ctx)
}

func newProductUsageAPITest(t *testing.T) (*webProductUsageGRPCApi, *gorm.DB) {
	t.Helper()
	applicationLogger, err := commons.NewApplicationLogger()
	require.NoError(t, err)
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	require.NoError(t, err)
	require.NoError(t, database.Exec(`CREATE TABLE projects (id integer primary key, organization_id integer not null, status text not null)`).Error)
	require.NoError(t, database.Exec(`CREATE TABLE product_usages (
		id integer primary key autoincrement, organization_id integer not null, project_id integer not null,
		usage_type text not null, usages integer not null, unit text not null,
		occurred_at datetime not null, created_date datetime default current_timestamp not null, updated_date datetime,
		status text default 'ACTIVE' not null, created_actor_type text not null, created_actor_id integer not null,
		updated_actor_type text, updated_actor_id integer
	)`).Error)
	require.NoError(t, database.Exec(`INSERT INTO projects (id, organization_id, status) VALUES
		(100, 10, 'ACTIVE'), (101, 10, 'ACTIVE'), (200, 20, 'ACTIVE')`).Error)
	postgres := &productUsageAPITestPostgres{db: database}
	return &webProductUsageGRPCApi{
		logger:              applicationLogger,
		productUsageService: internal_productusage_service.NewProductUsageService(postgres, applicationLogger),
	}, database
}

func productUsageAPIContext(authType authentication.IdentityType, organizationID, projectID uint64) context.Context {
	subject := authentication.Identity{ID: 1}
	proof := authentication.Proof{}
	switch authType {
	case authentication.IdentityUser:
		subject.Type = authentication.IdentityUser
		proof.Method = authentication.AuthenticationUserSession
		proof.Reference = authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "test-session"}
	case authentication.IdentityProjectCredential:
		subject.Type = authentication.IdentityProjectCredential
		proof.Method = authentication.AuthenticationProjectCredential
		proof.Audience = authentication.AudienceManagement
		proof.Reference = authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "1"}
	case authentication.IdentityOrganizationCredential:
		subject.Type = authentication.IdentityOrganizationCredential
		proof.Method = authentication.AuthenticationOrganizationCredential
		proof.Reference = authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "1"}
	case authentication.IdentityService:
		subject.Type = authentication.IdentityService
		subject.Issuer = "test-service"
		proof.Method = authentication.AuthenticationServiceAssertion
		proof.Audience = authentication.AudienceRapidaInternal
		proof.Reference = authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "test-key"}
	}
	principal, err := authentication.NewDirectPrincipal(subject, authentication.Tenant{OrganizationID: organizationID, ProjectID: projectID}, proof, nil)
	if err != nil {
		panic(err)
	}
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), principal)
	if err != nil {
		panic(err)
	}
	return ctx
}

func productUsageAPIRequest(usageType string, quantity int64, occurredAt time.Time) *protos.CreateProductUsageRequest {
	return &protos.CreateProductUsageRequest{
		UsageType:  usageType,
		Usages:     quantity,
		Unit:       string(types.ProductUsageUnitNanosecond),
		OccurredAt: timestamppb.New(occurredAt),
	}
}

func TestCreateProductUsageReturnsPersistedUsage(t *testing.T) {
	for _, authType := range []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential, authentication.IdentityService} {
		t.Run(string(authType), func(t *testing.T) {
			api, database := newProductUsageAPITest(t)
			occurredAt := time.Date(2026, time.August, 29, 5, 0, 0, 123456789, time.FixedZone("IST", 19800))

			response, err := api.CreateProductUsage(
				productUsageAPIContext(authType, 10, 100),
				productUsageAPIRequest(string(types.ProductUsageSTTDuration), 100, occurredAt),
			)
			require.NoError(t, err)
			require.True(t, response.GetSuccess())
			require.NotZero(t, response.GetData().GetId())
			require.Equal(t, uint64(100), response.GetData().GetProjectId())
			require.Equal(t, occurredAt.UTC().Truncate(time.Microsecond), response.GetData().GetOccurredAt().AsTime())
			require.Equal(t, string(types.ProductUsageSTTDuration), response.GetData().GetUsageType())
			require.Equal(t, int64(100), response.GetData().GetUsages())
			require.Equal(t, string(types.ProductUsageUnitNanosecond), response.GetData().GetUnit())

			var usage internal_entity.ProductUsage
			require.NoError(t, database.Take(&usage).Error)
			require.Equal(t, response.GetData().GetId(), usage.Id)
			require.Equal(t, string(authType), usage.CreatedActorType)
		})
	}
}

func TestCreateProductUsageRejectsMissingAuthProjectAndInvalidInput(t *testing.T) {
	api, _ := newProductUsageAPITest(t)
	request := productUsageAPIRequest(string(types.ProductUsageSTTDuration), 1, time.Now())

	_, err := api.CreateProductUsage(context.Background(), request)
	require.Equal(t, codes.Unauthenticated, status.Code(err))

	_, err = api.CreateProductUsage(productUsageAPIContext(authentication.IdentityUser, 10, 0), request)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Equal(t, "project context is required", status.Convert(err).Message())

	request.Usages = 0
	_, err = api.CreateProductUsage(productUsageAPIContext(authentication.IdentityUser, 10, 100), request)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestProductUsageListsRequireTenantBeforeService(t *testing.T) {
	api := &webProductUsageGRPCApi{}
	_, err := api.GetProductUsages(productUsageAPIContext(authentication.IdentityUser, 10, 0), &protos.GetProductUsagesRequest{})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Equal(t, "project context is required", status.Convert(err).Message())

	_, err = api.GetOrganizationUsages(productUsageAPIContext(authentication.IdentityUser, 0, 0), &protos.GetOrganizationUsagesRequest{})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Equal(t, "organization context is required", status.Convert(err).Message())
}

func TestGetProductUsagesReturnsOnlyAuthenticatedProjectType(t *testing.T) {
	api, _ := newProductUsageAPITest(t)
	base := time.Date(2026, time.August, 29, 5, 0, 0, 0, time.UTC)
	projectContext := productUsageAPIContext(authentication.IdentityUser, 10, 100)

	first, err := api.CreateProductUsage(projectContext, productUsageAPIRequest(string(types.ProductUsageSTTDuration), 10, base))
	require.NoError(t, err)
	second, err := api.CreateProductUsage(projectContext, productUsageAPIRequest(string(types.ProductUsageSTTDuration), 20, base.Add(time.Minute)))
	require.NoError(t, err)
	_, err = api.CreateProductUsage(projectContext, productUsageAPIRequest(string(types.ProductUsageLLMDuration), 30, base.Add(2*time.Minute)))
	require.NoError(t, err)
	_, err = api.CreateProductUsage(productUsageAPIContext(authentication.IdentityProjectCredential, 10, 101), productUsageAPIRequest(string(types.ProductUsageSTTDuration), 40, base.Add(3*time.Minute)))
	require.NoError(t, err)

	response, err := api.GetProductUsages(projectContext, &protos.GetProductUsagesRequest{
		UsageType: string(types.ProductUsageSTTDuration),
		Criterias: []*protos.Criteria{{Key: "usages", Logic: ">=", Value: "10"}},
		Paginate:  &protos.Paginate{Page: 2, PageSize: 1},
	})
	require.NoError(t, err)
	require.True(t, response.GetSuccess())
	require.Equal(t, uint32(2), response.GetPaginated().GetTotalItem())
	require.Equal(t, uint32(2), response.GetPaginated().GetCurrentPage())
	require.Len(t, response.GetData(), 1)
	require.Equal(t, first.GetData().GetId(), response.GetData()[0].GetId())
	require.Equal(t, base, response.GetData()[0].GetOccurredAt().AsTime())
	require.Equal(t, int64(10), response.GetData()[0].GetUsages())
	require.Equal(t, string(types.ProductUsageSTTDuration), response.GetData()[0].GetUsageType())
	require.Equal(t, string(types.ProductUsageUnitNanosecond), response.GetData()[0].GetUnit())
	require.NotEqual(t, second.GetData().GetId(), response.GetData()[0].GetId())

	_, err = api.GetProductUsages(projectContext, &protos.GetProductUsagesRequest{})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestGetOrganizationUsagesReturnsProjectsForAuthenticatedOrganization(t *testing.T) {
	api, _ := newProductUsageAPITest(t)
	base := time.Date(2026, time.August, 29, 5, 0, 0, 0, time.UTC)
	_, err := api.CreateProductUsage(productUsageAPIContext(authentication.IdentityUser, 10, 100), productUsageAPIRequest(string(types.ProductUsageSTTDuration), 10, base))
	require.NoError(t, err)
	wanted, err := api.CreateProductUsage(productUsageAPIContext(authentication.IdentityProjectCredential, 10, 101), productUsageAPIRequest(string(types.ProductUsageLLMDuration), 20, base.Add(time.Minute)))
	require.NoError(t, err)
	_, err = api.CreateProductUsage(productUsageAPIContext(authentication.IdentityProjectCredential, 20, 200), productUsageAPIRequest(string(types.ProductUsageLLMDuration), 30, base.Add(2*time.Minute)))
	require.NoError(t, err)

	response, err := api.GetOrganizationUsages(
		productUsageAPIContext(authentication.IdentityOrganizationCredential, 10, 0),
		&protos.GetOrganizationUsagesRequest{
			Criterias: []*protos.Criteria{{Key: "usageType", Value: string(types.ProductUsageLLMDuration)}},
			Paginate:  &protos.Paginate{Page: 1, PageSize: 10},
		},
	)
	require.NoError(t, err)
	require.Equal(t, uint32(1), response.GetPaginated().GetTotalItem())
	require.Len(t, response.GetData(), 1)
	require.Equal(t, wanted.GetData().GetId(), response.GetData()[0].GetId())
	require.Equal(t, base.Add(time.Minute), response.GetData()[0].GetOccurredAt().AsTime())
	require.Equal(t, int64(20), response.GetData()[0].GetUsages())
	require.Equal(t, string(types.ProductUsageLLMDuration), response.GetData()[0].GetUsageType())
	require.Equal(t, string(types.ProductUsageUnitNanosecond), response.GetData()[0].GetUnit())
	require.Equal(t, uint64(101), response.GetData()[0].GetProjectId())

	_, err = api.GetOrganizationUsages(productUsageAPIContext(authentication.IdentityProjectCredential, 10, 100), &protos.GetOrganizationUsagesRequest{})
	require.NoError(t, err)
}

func TestProductUsageMethodsMapPersistenceErrors(t *testing.T) {
	api, _ := newProductUsageAPITest(t)
	api.productUsageService = failingProductUsageService{}
	projectContext := productUsageAPIContext(authentication.IdentityUser, 10, 100)

	_, err := api.CreateProductUsage(projectContext, productUsageAPIRequest(string(types.ProductUsageSTTDuration), 1, time.Now()))
	require.Equal(t, codes.Internal, status.Code(err))
	_, err = api.GetProductUsages(projectContext, &protos.GetProductUsagesRequest{UsageType: string(types.ProductUsageSTTDuration)})
	require.Equal(t, codes.Internal, status.Code(err))
	_, err = api.GetOrganizationUsages(productUsageAPIContext(authentication.IdentityUser, 10, 0), &protos.GetOrganizationUsagesRequest{})
	require.Equal(t, codes.Internal, status.Code(err))
}

func TestProductUsageListsReturnEmptyData(t *testing.T) {
	api, _ := newProductUsageAPITest(t)
	project, err := api.GetProductUsages(productUsageAPIContext(authentication.IdentityUser, 10, 100), &protos.GetProductUsagesRequest{
		UsageType: string(types.ProductUsageSTTDuration), Paginate: &protos.Paginate{Page: 2, PageSize: 10},
	})
	require.NoError(t, err)
	require.True(t, project.GetSuccess())
	require.Empty(t, project.GetData())
	require.Zero(t, project.GetPaginated().GetTotalItem())
	require.Equal(t, uint32(2), project.GetPaginated().GetCurrentPage())

	organization, err := api.GetOrganizationUsages(productUsageAPIContext(authentication.IdentityUser, 10, 0), &protos.GetOrganizationUsagesRequest{})
	require.NoError(t, err)
	require.True(t, organization.GetSuccess())
	require.Empty(t, organization.GetData())
	require.Zero(t, organization.GetPaginated().GetTotalItem())
	require.Zero(t, organization.GetPaginated().GetCurrentPage())
}

func TestOrganizationUsageSummary(t *testing.T) {
	api, db := newProductUsageAPITest(t)
	ctx := productUsageAPIContext(authentication.IdentityUser, 10, 0)
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for _, quantity := range []int64{100, 200} {
		_, err := api.CreateProductUsage(productUsageAPIContext(authentication.IdentityUser, 10, 100), &protos.CreateProductUsageRequest{UsageType: "llm_duration", Unit: "nanosecond", Usages: quantity, OccurredAt: timestamppb.New(from)})
		require.NoError(t, err)
	}
	request := &protos.GetOrganizationUsageSummaryRequest{Criterias: []*protos.Criteria{
		{Key: "occurredAt", Logic: ">=", Value: from.Format(time.RFC3339)},
		{Key: "occurredAt", Logic: "<", Value: from.AddDate(0, 1, 0).Format(time.RFC3339)},
	}}
	response, err := api.GetOrganizationUsageSummary(ctx, request)
	require.NoError(t, err)
	require.True(t, response.GetSuccess())
	require.Len(t, response.GetData(), 1)
	require.Equal(t, int64(300), response.Data[0].Total)
	require.Equal(t, uint64(2), response.Data[0].EventCount)
	require.Equal(t, uint64(100), response.Data[0].ProjectId)
	require.Equal(t, []string{"connected_minutes", "web_minutes", "inbound_minutes", "outbound_minutes", "sip_minutes", "transferred_minutes", "phone_numbers", "sessions", "concurrent_sessions", "input_tokens", "cached_input_tokens", "output_tokens", "recorded_minutes", "recording_storage_gb", "documents_added", "stored_documents", "embedding_tokens", "knowledge_storage_gb", "analysis_runs", "tool_calls"}, response.UnmeasuredMeasures)
	_, err = api.GetOrganizationUsageSummary(context.Background(), request)
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = api.GetOrganizationUsageSummary(productUsageAPIContext(authentication.IdentityUser, 0, 0), request)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	_, err = api.GetOrganizationUsageSummary(productUsageAPIContext(authentication.IdentityProjectCredential, 10, 100), request)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	request.Criterias = append(request.Criterias, &protos.Criteria{Key: "projectId", Logic: "=", Value: "200"})
	_, err = api.GetOrganizationUsageSummary(ctx, request)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.NoError(t, db.Exec("DROP TABLE product_usages").Error)
	request.Criterias = request.Criterias[:2]
	_, err = api.GetOrganizationUsageSummary(ctx, request)
	require.Equal(t, codes.Internal, status.Code(err))
	require.NotContains(t, err.Error(), "product_usages")
}

func TestOrganizationUsageSummaryRejectsInvalidCriteria(t *testing.T) {
	api, _ := newProductUsageAPITest(t)
	ctx := productUsageAPIContext(authentication.IdentityUser, 10, 0)
	bounds := []*protos.Criteria{{Key: "occurredAt", Logic: ">=", Value: "2026-11-01T00:00:00Z"}, {Key: "occurredAt", Logic: "<", Value: "2026-12-01T00:00:00Z"}}
	for _, test := range []struct {
		name     string
		criteria []*protos.Criteria
	}{
		{"missing", nil},
		{"missing end", bounds[:1]},
		{"nil criterion", append(append([]*protos.Criteria{}, bounds...), nil)},
		{"unknown", append(append([]*protos.Criteria{}, bounds...), &protos.Criteria{Key: "organizationId", Logic: "=", Value: "20"})},
		{"duplicate", append(append([]*protos.Criteria{}, bounds...), bounds[0])},
		{"oversize range", []*protos.Criteria{bounds[0], {Key: "occurredAt", Logic: "<", Value: "2028-12-01T00:00:00Z"}}},
		{"reversed", []*protos.Criteria{bounds[1], {Key: "occurredAt", Logic: ">=", Value: "2027-01-01T00:00:00Z"}}},
		{"malformed date", []*protos.Criteria{bounds[1], {Key: "occurredAt", Logic: ">=", Value: "invalid"}}},
		{"invalid project", append(append([]*protos.Criteria{}, bounds...), &protos.Criteria{Key: "projectId", Logic: "=", Value: "0"})},
		{"unsupported usage", append(append([]*protos.Criteria{}, bounds...), &protos.Criteria{Key: "usageType", Logic: "=", Value: "connected_minutes"})},
		{"unsupported unit", append(append([]*protos.Criteria{}, bounds...), &protos.Criteria{Key: "unit", Logic: "=", Value: "minute"})},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := api.GetOrganizationUsageSummary(ctx, &protos.GetOrganizationUsageSummaryRequest{Criterias: test.criteria})
			require.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}
}

func TestOrganizationUsageSummaryPreservesCancellation(t *testing.T) {
	api, _ := newProductUsageAPITest(t)
	for _, failure := range []error{context.Canceled, context.DeadlineExceeded} {
		api.productUsageService = failingProductUsageService{summaryError: failure}
		_, err := api.GetOrganizationUsageSummary(productUsageAPIContext(authentication.IdentityUser, 10, 0), &protos.GetOrganizationUsageSummaryRequest{Criterias: []*protos.Criteria{
			{Key: "occurredAt", Logic: ">=", Value: "2026-11-01T00:00:00Z"},
			{Key: "occurredAt", Logic: "<", Value: "2026-12-01T00:00:00Z"},
		}})
		require.Equal(t, status.Code(status.FromContextError(failure).Err()), status.Code(err))
	}
}

func TestOrganizationUsageSummaryPreservesSubMicrosecondBounds(t *testing.T) {
	api, _ := newProductUsageAPITest(t)
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	_, err := api.CreateProductUsage(productUsageAPIContext(authentication.IdentityUser, 10, 100), &protos.CreateProductUsageRequest{UsageType: "llm_duration", Unit: "nanosecond", Usages: 100, OccurredAt: timestamppb.New(at)})
	require.NoError(t, err)
	for _, test := range []struct {
		name     string
		from, to time.Time
		want     int
	}{
		{"fractional end includes midnight", at.Add(-time.Second), at.Add(time.Nanosecond), 1},
		{"fractional start excludes midnight", at.Add(time.Nanosecond), at.Add(time.Second), 0},
		{"exact end excludes midnight", at.Add(-time.Second), at, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			response, err := api.GetOrganizationUsageSummary(productUsageAPIContext(authentication.IdentityUser, 10, 0), &protos.GetOrganizationUsageSummaryRequest{Criterias: []*protos.Criteria{
				{Key: "occurredAt", Logic: ">=", Value: test.from.Format(time.RFC3339Nano)},
				{Key: "occurredAt", Logic: "<", Value: test.to.Format(time.RFC3339Nano)},
			}})
			require.NoError(t, err)
			require.Len(t, response.Data, test.want)
		})
	}
}
