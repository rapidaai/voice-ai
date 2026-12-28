package internal_service

import (
	"context"
	"time"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/protos"
)

// OrganizationAuditQuery contains controller-validated audit filters and actor visibility.
type OrganizationAuditQuery struct {
	Category         string
	Outcome          string
	ActorID          *uint64
	FromDate         time.Time
	ToDate           time.Time
	ShowActorDetails bool
}

type OrganizationService interface {
	Create(ctx context.Context, auth authentication.Principal, OrganizationName string,
		organizationSize string,
		organizationIndustry string,
		organizationContact *string,
		organizationContactName *string,
		organizationContactPhone *string) (*internal_entity.Organization, error)
	Get(ctx context.Context, organizationId uint64) (*internal_entity.Organization, error)
	Update(ctx context.Context, auth authentication.Principal,
		organizationId uint64,
		organizationName *string,
		organizationIndustry *string,
		organizationContact *string,
		organizationSize *string,
		organizationContactName *string,
		organizationContactPhone *string) (*internal_entity.Organization, error)
	List(ctx context.Context, auth authentication.Principal, name string, paginate *protos.Paginate) (int64, []*internal_entity.Organization, error)
	ListAuditEvents(ctx context.Context, auth authentication.Principal, query OrganizationAuditQuery, paginate *protos.Paginate) (int64, []*internal_entity.OrganizationAuditEvent, error)
}
