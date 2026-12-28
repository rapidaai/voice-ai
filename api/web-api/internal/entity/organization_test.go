package internal_entity

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	gorm_model "github.com/rapidaai/pkg/models/gorm"
	"gorm.io/gorm/schema"
)

func TestOrganizationContactFields(t *testing.T) {
	organization := Organization{
		ContactEmail: "billing@example.com",
		ContactName:  "Alex Morgan",
		ContactPhone: "+1 555 0100",
	}
	encoded, err := json.Marshal(organization)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["contact"] != organization.ContactEmail || fields["contactName"] != organization.ContactName || fields["contactPhone"] != organization.ContactPhone {
		t.Fatalf("organization contact fields = %v", fields)
	}
	model, err := schema.Parse(&organization, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	email := model.FieldsByDBName["contact"]
	if email == nil || email.Name != "ContactEmail" || email.Size != 200 || !email.NotNull {
		t.Fatalf("contact email does not map to the existing column: %+v", email)
	}
	for column, dataType := range map[string]string{"contact_name": "varchar(120)", "contact_phone": "varchar(32)"} {
		field := model.FieldsByDBName[column]
		if field == nil || string(field.DataType) != dataType || !field.NotNull || !field.HasDefaultValue || field.DefaultValue != "" {
			t.Fatalf("%s does not match the contact migration: %+v", column, field)
		}
	}
}

func TestOrganizationAuditEventColumns(t *testing.T) {
	model, err := schema.Parse(&OrganizationAuditEvent{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	if model.Table != "organization_audit_events" {
		t.Fatalf("table = %q", model.Table)
	}
	expected := []string{
		"id", "organization_id", "created_date", "created_actor_type", "created_actor_id",
		"updated_actor_type", "updated_actor_id", "action", "category", "outcome", "summary",
	}
	if len(model.DBNames) != len(expected) {
		t.Fatalf("unexpected audit columns: %v", model.DBNames)
	}
	for _, column := range expected {
		if model.FieldsByDBName[column] == nil {
			t.Fatalf("missing audit column %q", column)
		}
	}
	for _, column := range []string{"id", "organization_id", "created_date", "action", "category", "outcome", "summary", "created_actor_type", "created_actor_id"} {
		field := model.FieldsByDBName[column]
		if !field.Creatable || field.Updatable {
			t.Fatalf("audit column %q must be create-only", column)
		}
	}
	for _, name := range []string{"ActorName", "ActorEmail"} {
		field := model.FieldsByName[name]
		if field == nil || field.DBName != "" || field.Creatable || field.Updatable {
			t.Fatalf("actor read field %q must not be persisted: %+v", name, field)
		}
	}
}

func TestOrganizationAuditEventJSONHidesActors(t *testing.T) {
	event := OrganizationAuditEvent{
		ActorAudit: gorm_model.ActorAudit{CreatedActorType: "system", CreatedActorID: 41},
		Summary:    "Organization contact updated.",
		ActorName:  "Private actor", ActorEmail: "private@example.com",
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["summary"] != event.Summary {
		t.Fatalf("summary = %v", fields["summary"])
	}
	for key := range fields {
		if strings.Contains(strings.ToLower(key), "actor") || key == "updatedDate" || key == "status" {
			t.Fatalf("audit JSON exposes unsupported field %q", key)
		}
	}
}

func TestOrganizationAuditEventBeforeCreate(t *testing.T) {
	event := &OrganizationAuditEvent{}
	if err := event.BeforeCreate(nil); err != nil {
		t.Fatal(err)
	}
	if event.ID == 0 || time.Time(event.CreatedDate).IsZero() {
		t.Fatal("audit creation must initialize ID and creation time")
	}
	if time.Time(event.CreatedDate).Location() != time.UTC {
		t.Fatal("audit creation time must use UTC")
	}
	created := gorm_model.TimeWrapper(time.Date(2026, time.December, 20, 0, 0, 0, 0, time.UTC))
	event = &OrganizationAuditEvent{ID: 117, CreatedDate: created}
	if err := event.BeforeCreate(nil); err != nil {
		t.Fatal(err)
	}
	if event.ID != 117 || event.CreatedDate != created {
		t.Fatal("audit creation replaced the supplied ID or creation time")
	}
}

func TestOrganizationAuditEventBeforeCreateUsesUTC(t *testing.T) {
	created := time.Date(2026, time.December, 20, 9, 30, 0, 0, time.FixedZone("IST", 5*60*60+30*60))
	event := &OrganizationAuditEvent{ID: 117, CreatedDate: gorm_model.TimeWrapper(created)}
	if err := event.BeforeCreate(nil); err != nil {
		t.Fatal(err)
	}
	stored := time.Time(event.CreatedDate)
	if !stored.Equal(created) || stored.Location() != time.UTC {
		t.Fatalf("audit creation must preserve the instant in UTC, got %v", stored)
	}
}
