package internal_entity

import (
	gorm_model "github.com/rapidaai/pkg/models/gorm"
)

type ProductUsage struct {
	gorm_model.Audited
	gorm_model.Mutable
	gorm_model.Organizational

	UsageType  string                 `json:"usageType" gorm:"column:usage_type;type:varchar(100);not null"`
	Usages     int64                  `json:"usages" gorm:"type:bigint;not null"`
	Unit       string                 `json:"unit" gorm:"type:varchar(32);not null"`
	OccurredAt gorm_model.TimeWrapper `json:"occurredAt" gorm:"column:occurred_at;type:timestamp(6);not null"`
}

func (ProductUsage) TableName() string {
	return "product_usages"
}

// UsageTotal contains recorded measurements for one project, usage type, and unit.
type UsageTotal struct {
	ProjectId  uint64 `json:"projectId"`
	UsageType  string `json:"usageType"`
	Unit       string `json:"unit"`
	Total      int64  `json:"total"`
	EventCount uint64 `json:"eventCount"`
}
