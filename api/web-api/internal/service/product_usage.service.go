package internal_service

import (
	"context"
	"time"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/protos"
)

type ProductUsageService interface {
	CreateProductUsage(context.Context, authentication.Principal, *protos.CreateProductUsageRequest) (*internal_entity.ProductUsage, error)
	GetProductUsages(context.Context, authentication.Principal, string, []*protos.Criteria, *protos.Paginate) (int64, []*internal_entity.ProductUsage, error)
	GetOrganizationUsages(context.Context, authentication.Principal, []*protos.Criteria, *protos.Paginate) (int64, []*internal_entity.ProductUsage, error)
	GetOrganizationUsageSummary(ctx context.Context, organizationID, projectID uint64, usageType, unit string, from, to time.Time) ([]*internal_entity.UsageTotal, error)
	GetDashboardUsage(context.Context, authentication.Principal, time.Time, time.Time) (*protos.DashboardUsageSection, error)
}
