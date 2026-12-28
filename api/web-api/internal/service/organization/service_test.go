package internal_organization_service

import (
	"context"
	"errors"
	"testing"
	"time"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/connectors"
	pkg_errors "github.com/rapidaai/pkg/errors"
	gorm_models "github.com/rapidaai/pkg/models/gorm"
	"github.com/rapidaai/protos"
	"google.golang.org/protobuf/proto"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type organizationTestPostgres struct{ db *gorm.DB }

func (p *organizationTestPostgres) Connect(context.Context) error    { return nil }
func (p *organizationTestPostgres) Name() string                     { return "organization-test" }
func (p *organizationTestPostgres) IsConnected(context.Context) bool { return true }
func (p *organizationTestPostgres) Disconnect(context.Context) error { return nil }
func (p *organizationTestPostgres) Query(ctx context.Context, query string, dest interface{}) error {
	return p.DB(ctx).Raw(query).Scan(dest).Error
}
func (p *organizationTestPostgres) DB(ctx context.Context) *gorm.DB { return p.db.WithContext(ctx) }

var _ connectors.PostgresConnector = (*organizationTestPostgres)(nil)

func organizationPrincipal(t *testing.T, organizationID uint64, permissions ...authentication.PermissionKey) authentication.Principal {
	t.Helper()
	principal, err := authentication.NewDirectPrincipal(authentication.Identity{Type: authentication.IdentityUser, ID: 11}, authentication.Tenant{OrganizationID: organizationID}, authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "organization-test"}}, permissions)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func newOrganizationServiceTest(t *testing.T) (internal_service.OrganizationService, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	for _, statement := range []string{
		`CREATE TABLE organizations (id INTEGER PRIMARY KEY, name TEXT NOT NULL, description TEXT, industry TEXT, size TEXT, contact TEXT, contact_name TEXT NOT NULL DEFAULT '', contact_phone TEXT NOT NULL DEFAULT '', status TEXT, created_date DATETIME, updated_date DATETIME, created_actor_type TEXT, created_actor_id INTEGER, updated_actor_type TEXT, updated_actor_id INTEGER)`,
		`CREATE TABLE user_auths (id INTEGER PRIMARY KEY, name TEXT, email TEXT, status TEXT)`,
		`CREATE TABLE role_definitions (id INTEGER PRIMARY KEY, organization_id INTEGER, status TEXT, scope_type TEXT, subject_type TEXT, definition_type TEXT)`,
		`CREATE TABLE user_organization_roles (id INTEGER PRIMARY KEY, user_auth_id INTEGER, organization_id INTEGER, role_definition_id INTEGER, role_scope_type TEXT, role_subject_type TEXT, status TEXT, created_date DATETIME, updated_date DATETIME, created_actor_type TEXT, created_actor_id INTEGER, updated_actor_type TEXT, updated_actor_id INTEGER)`,
		`CREATE TABLE billing_plans (id INTEGER PRIMARY KEY, slug TEXT, is_default BOOLEAN, is_active BOOLEAN)`,
		`CREATE TABLE billing_subscriptions (id INTEGER PRIMARY KEY, organization_id INTEGER UNIQUE, billing_plan_id INTEGER, billing_interval TEXT, current_period_start DATETIME, current_period_end DATETIME, metadata TEXT DEFAULT '{}', status TEXT, created_date DATETIME, updated_date DATETIME, created_actor_type TEXT, created_actor_id INTEGER, updated_actor_type TEXT, updated_actor_id INTEGER, provider_binding_id INTEGER, provider_subscription_id TEXT, provider_price_id TEXT, subscription_state TEXT NOT NULL DEFAULT 'UNLINKED', cancel_at_period_end BOOLEAN NOT NULL DEFAULT false, pending_change_kind TEXT, pending_billing_plan_id INTEGER, pending_change_effective_at DATETIME, provider_synced_at DATETIME)`,
		`CREATE TABLE organization_audit_events (id INTEGER PRIMARY KEY, organization_id INTEGER, created_date DATETIME, created_actor_type TEXT, created_actor_id INTEGER, updated_actor_type TEXT, updated_actor_id INTEGER, action TEXT, category TEXT, outcome TEXT, summary TEXT)`,
		`INSERT INTO user_auths VALUES (11,'Alex','alex@example.com','ACTIVE'),(12,'Former','former@example.com','ACTIVE'),(13,'Disabled','disabled@example.com','ARCHIEVE')`,
		`INSERT INTO organizations (id,name,industry,size,contact,contact_name,contact_phone,status) VALUES (22,'Acme_100%','software','agency','contact@example.com','Alex','123','ACTIVE'),(23,'Other','finance','enterprise','private@example.com','','','ACTIVE'),(24,'Archived','','','','','','ARCHIEVE')`,
		`INSERT INTO role_definitions VALUES (101,NULL,'ACTIVE','ORGANIZATION','USER','BUILT_IN'),(102,NULL,'ACTIVE','ORGANIZATION','USER','BUILT_IN'),(103,23,'ACTIVE','ORGANIZATION','USER','CUSTOM'),(104,NULL,'ARCHIEVE','ORGANIZATION','USER','BUILT_IN')`,
		`INSERT INTO user_organization_roles (user_auth_id,organization_id,role_definition_id,role_scope_type,role_subject_type,status) VALUES (11,22,101,'ORGANIZATION','USER','ACTIVE'),(11,22,102,'ORGANIZATION','USER','ACTIVE'),(12,22,101,'ORGANIZATION','USER','ARCHIEVE'),(11,23,101,'ORGANIZATION','USER','INVITED'),(11,24,101,'ORGANIZATION','USER','ACTIVE')`,
		`INSERT INTO billing_plans VALUES (201,'launch',true,true)`,
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	return NewOrganizationService(nil, &organizationTestPostgres{db: db}), db
}

func TestOrganizationCreateProvisionsOwnerLaunchAndAudit(t *testing.T) {
	service, db := newOrganizationServiceTest(t)
	for _, selectedOrganization := range []uint64{0, 22} {
		organization, err := service.Create(context.Background(), organizationPrincipal(t, selectedOrganization), "New company", "agency", "software", proto.String("owner@example.com"), proto.String("Owner"), proto.String("+1 (555) 0100"))
		if err != nil {
			t.Fatal(err)
		}
		if organization.Name != "New company" || organization.ContactName != "Owner" || organization.ContactEmail != "owner@example.com" || organization.ContactPhone != "+1 (555) 0100" {
			t.Fatalf("organization=%+v", organization)
		}
		var assignment internal_entity.UserOrganizationRole
		if err := db.Where("organization_id = ?", organization.Id).Take(&assignment).Error; err != nil {
			t.Fatal(err)
		}
		if assignment.UserAuthId != 11 || assignment.RoleDefinitionID != 101 || assignment.CreatedActorID != 11 {
			t.Fatalf("owner=%+v", assignment)
		}
		var subscription internal_entity.BillingSubscription
		if err := db.Where("organization_id = ?", organization.Id).Take(&subscription).Error; err != nil {
			t.Fatal(err)
		}
		if subscription.BillingPlanID != 201 || subscription.BillingInterval != "monthly" || subscription.CreatedActorID != 11 {
			t.Fatalf("subscription=%+v", subscription)
		}
		var event internal_entity.OrganizationAuditEvent
		if err := db.Where("organization_id = ?", organization.Id).Take(&event).Error; err != nil {
			t.Fatal(err)
		}
		if event.Action != "organization.created" || event.Summary != "Organization created." || event.CreatedActorID != 11 || event.UpdatedActorID != 0 {
			t.Fatalf("event=%+v", event)
		}
	}
}

func TestOrganizationCreateRollsBackEveryDependentFailure(t *testing.T) {
	for _, failedTable := range []string{"user_organization_roles", "billing_subscriptions", "organization_audit_events"} {
		t.Run(failedTable, func(t *testing.T) {
			service, db := newOrganizationServiceTest(t)
			before := make(map[string]int64)
			for _, table := range []string{"organizations", "user_organization_roles", "billing_subscriptions", "organization_audit_events"} {
				var count int64
				if err := db.Table(table).Count(&count).Error; err != nil {
					t.Fatal(err)
				}
				before[table] = count
			}
			if err := db.Exec("CREATE TRIGGER reject_insert BEFORE INSERT ON " + failedTable + " BEGIN SELECT RAISE(ABORT, 'forced failure'); END").Error; err != nil {
				t.Fatal(err)
			}
			_, err := service.Create(context.Background(), organizationPrincipal(t, 22), "Rollback", "", "", nil, nil, nil)
			if err == nil {
				t.Fatal("creation succeeded despite dependent failure")
			}
			for table, expected := range before {
				var count int64
				if err := db.Table(table).Count(&count).Error; err != nil {
					t.Fatal(err)
				}
				if count != expected {
					t.Fatalf("%s retained a partial write", table)
				}
			}
		})
	}
}

func TestOrganizationCreateRequiresOwnerAndLaunchCatalog(t *testing.T) {
	for _, statement := range []string{"DELETE FROM billing_plans", "UPDATE role_definitions SET status = 'ARCHIEVE' WHERE id = 101"} {
		t.Run(statement, func(t *testing.T) {
			service, db := newOrganizationServiceTest(t)
			if err := db.Exec(statement).Error; err != nil {
				t.Fatal(err)
			}
			if _, err := service.Create(context.Background(), organizationPrincipal(t, 0), "Unavailable", "", "", nil, nil, nil); err == nil {
				t.Fatal("creation succeeded with missing prerequisite")
			}
			var count int64
			if err := db.Table("organizations").Where("name = ?", "Unavailable").Count(&count).Error; err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatal("partial organization persisted")
			}
		})
	}
}

func TestOrganizationUpdateRecordsActorAndSkipsUnchangedFields(t *testing.T) {
	var notFound pkg_errors.OrganizationNotFoundError
	service, db := newOrganizationServiceTest(t)
	principal := organizationPrincipal(t, 22)
	request := &protos.UpdateOrganizationRequest{OrganizationId: 22, OrganizationName: proto.String("After"), OrganizationContactPhone: proto.String("")}
	organization, err := service.Update(context.Background(), principal, request.GetOrganizationId(), request.OrganizationName, request.OrganizationIndustry, request.OrganizationContact, request.OrganizationSize, request.OrganizationContactName, request.OrganizationContactPhone)
	if err != nil {
		t.Fatal(err)
	}
	if organization.Name != "After" || organization.ContactPhone != "" || organization.ContactName != "Alex" || organization.ContactEmail != "contact@example.com" || organization.UpdatedActorID != 11 {
		t.Fatalf("updated=%+v", organization)
	}
	var events []internal_entity.OrganizationAuditEvent
	if err := db.Order("id").Find(&events).Error; err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Summary != "Organization profile updated." || events[1].Summary != "Organization contact updated." {
		t.Fatalf("events=%+v", events)
	}
	if _, err := service.Update(context.Background(), principal, request.GetOrganizationId(), request.OrganizationName, request.OrganizationIndustry, request.OrganizationContact, request.OrganizationSize, request.OrganizationContactName, request.OrganizationContactPhone); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&internal_entity.OrganizationAuditEvent{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatal("unchanged fields generated duplicate events")
	}
	request.OrganizationId = 24
	if _, err := service.Update(context.Background(), organizationPrincipal(t, 24), request.GetOrganizationId(), request.OrganizationName, request.OrganizationIndustry, request.OrganizationContact, request.OrganizationSize, request.OrganizationContactName, request.OrganizationContactPhone); !errors.As(err, &notFound) {
		t.Fatalf("archived update=%v", err)
	}
	if _, err := service.Get(context.Background(), 24); !errors.As(err, &notFound) {
		t.Fatalf("archived get=%v", err)
	}
}

func TestOrganizationUpdateRollsBackWhenAuditFails(t *testing.T) {
	service, db := newOrganizationServiceTest(t)
	if err := db.Exec("CREATE TRIGGER reject_audit BEFORE INSERT ON organization_audit_events BEGIN SELECT RAISE(ABORT, 'forced failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	_, err := service.Update(context.Background(), organizationPrincipal(t, 22), 22, nil, nil, proto.String("changed@example.com"), nil, nil, nil)
	if err == nil {
		t.Fatal("update succeeded without audit record")
	}
	organization, err := service.Get(context.Background(), 22)
	if err != nil {
		t.Fatal(err)
	}
	if organization.ContactEmail != "contact@example.com" {
		t.Fatal("contact persisted despite audit failure")
	}
}

func TestOrganizationListUsesCanonicalMembershipAndLiteralFilter(t *testing.T) {
	service, db := newOrganizationServiceTest(t)
	for _, statement := range []string{
		`INSERT INTO user_organization_roles (user_auth_id,organization_id,role_definition_id,role_scope_type,role_subject_type,status) VALUES (11,23,103,'PROJECT','USER','ACTIVE'),(11,23,104,'ORGANIZATION','USER','ACTIVE'),(11,22,103,'ORGANIZATION','USER','ACTIVE')`,
		`INSERT INTO organizations (id,name,status) VALUES (25,'AcmeX100Y','ACTIVE')`,
		`INSERT INTO user_organization_roles (user_auth_id,organization_id,role_definition_id,role_scope_type,role_subject_type,status) VALUES (11,25,101,'ORGANIZATION','USER','ACTIVE')`,
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	principal := organizationPrincipal(t, 0)
	count, rows, err := service.List(context.Background(), principal, "", &protos.Paginate{Page: 1, PageSize: 10})
	if err != nil || count != 2 || len(rows) != 2 || rows[0].Id != 22 || rows[1].Id != 25 || rows[0].ContactEmail != "" {
		t.Fatalf("count=%d rows=%+v err=%v", count, rows, err)
	}
	count, rows, err = service.List(context.Background(), principal, "ACME_100%", &protos.Paginate{Page: 1, PageSize: 1})
	if err != nil || count != 1 || len(rows) != 1 || rows[0].Id != 22 {
		t.Fatalf("literal filter count=%d rows=%+v err=%v", count, rows, err)
	}
	count, rows, err = service.List(context.Background(), principal, "ACME_100%", &protos.Paginate{Page: 2, PageSize: 1})
	if err != nil || count != 1 || len(rows) != 0 {
		t.Fatalf("past-end count=%d rows=%+v err=%v", count, rows, err)
	}
	if err := db.Exec("UPDATE user_auths SET status = 'ARCHIEVE' WHERE id = 11").Error; err != nil {
		t.Fatal(err)
	}
	count, _, err = service.List(context.Background(), principal, "", &protos.Paginate{Page: 1, PageSize: 10})
	if err != nil || count != 0 {
		t.Fatalf("inactive user list count=%d err=%v", count, err)
	}
}

func TestOrganizationAuditFiltersAndActorPrivacy(t *testing.T) {
	service, db := newOrganizationServiceTest(t)
	if err := db.Exec("INSERT INTO user_organization_roles (user_auth_id,organization_id,role_definition_id,role_scope_type,role_subject_type,status) VALUES (13,22,101,'ORGANIZATION','USER','ACTIVE')").Error; err != nil {
		t.Fatal(err)
	}
	created := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	for _, event := range []internal_entity.OrganizationAuditEvent{
		{ID: 99, OrganizationID: 22, ActorAudit: gorm_models.ActorAudit{CreatedActorType: "user", CreatedActorID: 13}},
		{ID: 100, OrganizationID: 22, ActorAudit: gorm_models.ActorAudit{CreatedActorType: "user", CreatedActorID: 11}},
		{ID: 101, OrganizationID: 22, ActorAudit: gorm_models.ActorAudit{CreatedActorType: "user", CreatedActorID: 12}},
		{ID: 102, OrganizationID: 22, ActorAudit: gorm_models.ActorAudit{CreatedActorType: "system", CreatedActorID: 11}},
		{ID: 103, OrganizationID: 22, ActorAudit: gorm_models.ActorAudit{CreatedActorType: "service", CreatedActorID: 11}},
		{ID: 104, OrganizationID: 23, ActorAudit: gorm_models.ActorAudit{CreatedActorType: "user", CreatedActorID: 11}},
	} {
		event.CreatedDate, event.Action, event.Category, event.Outcome, event.Summary = gorm_models.TimeWrapper(created), "organization.updated", "ORGANIZATION", "SUCCEEDED", "Organization profile updated."
		if err := db.Create(&event).Error; err != nil {
			t.Fatal(err)
		}
	}
	query := internal_service.OrganizationAuditQuery{FromDate: created, ToDate: created.Add(time.Hour)}
	for _, mayReadMembers := range []bool{false, true} {
		principal := organizationPrincipal(t, 22)
		query.ShowActorDetails = mayReadMembers
		count, rows, err := service.ListAuditEvents(context.Background(), principal, query, &protos.Paginate{Page: 1, PageSize: 10})
		if err != nil || count != 5 || len(rows) != 5 {
			t.Fatalf("count=%d rows=%v err=%v", count, rows, err)
		}
		for index, row := range rows {
			if row.ID != uint64(103-index) {
				t.Fatal("audit order is not deterministic")
			}
			if row.ID == 100 && mayReadMembers {
				if row.ActorName != "Alex" || row.ActorEmail != "alex@example.com" {
					t.Fatalf("active actor=%v", row)
				}
			} else if row.ActorName != "" || row.ActorEmail != "" {
				t.Fatalf("private actor display leaked: %v", row)
			}
			if row.CreatedActorType == "system" && row.CreatedActorID != 11 {
				t.Fatal("native audit result changed the stored system identity")
			}
		}
	}
	for _, actor := range []struct {
		id    uint64
		count int64
	}{{0, 1}, {11, 2}, {12, 1}, {13, 1}} {
		filtered := query
		filtered.ActorID = &actor.id
		count, _, err := service.ListAuditEvents(context.Background(), organizationPrincipal(t, 22), filtered, &protos.Paginate{Page: 1, PageSize: 10})
		if err != nil || count != actor.count {
			t.Fatalf("actor=%d count=%d err=%v", actor.id, count, err)
		}
	}
}

func TestOrganizationListPropagatesCancellation(t *testing.T) {
	service, _ := newOrganizationServiceTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := service.List(ctx, organizationPrincipal(t, 22), "", &protos.Paginate{Page: 1, PageSize: 10}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled list=%v", err)
	}
	query := internal_service.OrganizationAuditQuery{FromDate: time.Now().UTC().Add(-time.Hour), ToDate: time.Now().UTC()}
	if _, _, err := service.ListAuditEvents(ctx, organizationPrincipal(t, 22), query, &protos.Paginate{Page: 1, PageSize: 10}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled audit list=%v", err)
	}
}
