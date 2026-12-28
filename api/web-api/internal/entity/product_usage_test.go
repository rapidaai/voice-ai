package internal_entity

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	gorm_model "github.com/rapidaai/pkg/models/gorm"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
)

func TestProductUsageUsesAuditedGeneratedID(t *testing.T) {
	entityType := reflect.TypeOf(ProductUsage{})
	audited, ok := entityType.FieldByName("Audited")
	if !ok {
		t.Fatal("ProductUsage.Audited is missing")
	}
	if !audited.Anonymous || audited.Type != reflect.TypeOf(gorm_model.Audited{}) {
		t.Fatalf("ProductUsage.Audited = %#v, want embedded Audited", audited)
	}
	if _, ok = entityType.FieldByName("UsageID"); ok {
		t.Fatal("ProductUsage must not contain UsageID")
	}
	if table := (ProductUsage{}).TableName(); table != "product_usages" {
		t.Fatalf("TableName()=%q, want product_usages", table)
	}
}

func TestProductUsageSupportsSharedCast(t *testing.T) {
	occurredAt := time.Date(2026, 12, 26, 10, 30, 0, 123456789, time.FixedZone("IST", 19800))
	usage := &ProductUsage{
		Audited:        gorm_model.Audited{Id: 42},
		Mutable:        gorm_model.Mutable{CreatedActorType: "service", CreatedActorID: 12345},
		Organizational: gorm_model.Organizational{OrganizationId: 99, ProjectId: 100},
		UsageType:      "stt_duration", Usages: math.MaxInt64, Unit: "nanosecond", OccurredAt: gorm_model.TimeWrapper(occurredAt),
	}
	var converted *protos.ProductUsage
	if err := utils.Cast(usage, &converted); err != nil {
		t.Fatal(err)
	}
	if converted.GetId() != 42 || converted.GetProjectId() != 100 || converted.GetUsageType() != usage.UsageType || converted.GetUsages() != math.MaxInt64 || converted.GetUnit() != usage.Unit || !converted.GetOccurredAt().AsTime().Equal(occurredAt) {
		t.Fatalf("usage conversion changed values: %v", converted)
	}
	encoded, err := json.Marshal(converted)
	if err != nil || strings.Contains(strings.ToLower(string(encoded)), "actor") || strings.Contains(string(encoded), "organizationId") {
		t.Fatalf("usage conversion exposed internal fields: %s error=%v", encoded, err)
	}
	value, err := usage.OccurredAt.Value()
	if err != nil || !value.(time.Time).Equal(occurredAt) {
		t.Fatalf("timestamp persistence changed: value=%v error=%v", value, err)
	}
	var items []*protos.ProductUsage
	if err := utils.Cast([]*ProductUsage{usage, nil}, &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[1] != nil || !items[0].GetOccurredAt().AsTime().Equal(occurredAt) {
		t.Fatalf("usage list conversion changed null entries: %v", items)
	}
	if err := utils.Cast((*ProductUsage)(nil), &converted); err != nil || converted != nil {
		t.Fatalf("nil usage conversion=%v error=%v", converted, err)
	}
}

func TestUsageTotalSupportsSharedCast(t *testing.T) {
	var converted *protos.UsageTotal
	err := utils.Cast(&UsageTotal{ProjectId: 100, UsageType: "llm_duration", Unit: "nanosecond", Total: math.MaxInt64, EventCount: 21}, &converted)
	if err != nil {
		t.Fatal(err)
	}
	if converted.ProjectId != 100 || converted.Total != math.MaxInt64 || converted.EventCount != 21 || converted.Unit != "nanosecond" || converted.UsageType != "llm_duration" {
		t.Fatalf("summary conversion changed values: %+v", converted)
	}
}
