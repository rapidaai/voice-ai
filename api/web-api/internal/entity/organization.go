package internal_entity

import (
	"time"

	"gorm.io/gorm"

	gorm_model "github.com/rapidaai/pkg/models/gorm"
	gorm_types "github.com/rapidaai/pkg/models/gorm/types"
)

type Organization struct {
	gorm_model.Audited
	gorm_model.Mutable
	Name         string `json:"name" gorm:"type:string;size:200;not null"`
	Description  string `json:"description" gorm:"type:string;size:400"`
	Size         string `json:"size" gorm:"type:string;size:100"`
	Industry     string `json:"industry" gorm:"type:string;size:200;not null"`
	ContactEmail string `json:"contact" gorm:"column:contact;type:string;size:200;not null"`
	ContactName  string `json:"contactName" gorm:"column:contact_name;type:varchar(120);not null;default:''"`
	ContactPhone string `json:"contactPhone" gorm:"column:contact_phone;type:varchar(32);not null;default:''"`
}

// OrganizationAuditEvent records an immutable summary of an organization change.
type OrganizationAuditEvent struct {
	gorm_model.ActorAudit

	// Audited also contains updated_date, which immutable audit events do not store.
	ID             uint64                 `json:"id" gorm:"column:id;type:bigint;primaryKey;<-:create"`
	CreatedDate    gorm_model.TimeWrapper `json:"createdDate" gorm:"column:created_date;type:timestamp;not null;default:NOW();<-:create"`
	OrganizationID uint64                 `json:"organizationId" gorm:"column:organization_id;type:bigint;not null;<-:create"`
	Action         string                 `json:"action" gorm:"column:action;type:varchar(200);not null;<-:create"`
	Category       string                 `json:"category" gorm:"column:category;type:varchar(32);not null;<-:create"`
	Outcome        string                 `json:"outcome" gorm:"column:outcome;type:varchar(32);not null;<-:create"`
	Summary        string                 `json:"summary" gorm:"column:summary;type:text;not null;<-:create"`

	// Read-only actor details are scoped to the caller and current organization membership.
	ActorName  string `json:"-" gorm:"-"`
	ActorEmail string `json:"-" gorm:"-"`
}

// TableName returns the organization audit history table.
func (OrganizationAuditEvent) TableName() string {
	return "organization_audit_events"
}

// BeforeCreate reuses repository identity and timestamp initialization.
func (event *OrganizationAuditEvent) BeforeCreate(tx *gorm.DB) error {
	audited := gorm_model.Audited{Id: event.ID, CreatedDate: event.CreatedDate}
	if err := audited.BeforeCreate(tx); err != nil {
		return err
	}
	event.ID = audited.Id
	// The timestamp column stores UTC without a time zone.
	event.CreatedDate = gorm_model.TimeWrapper(time.Time(audited.CreatedDate).UTC())
	return nil
}

type Vault struct {
	gorm_model.Audited
	gorm_model.Mutable
	gorm_model.Organizational
	Provider string                  `json:"provider" gorm:"type:string;size:200;not null"`
	Name     string                  `json:"name" gorm:"type:string;size:200;not null"`
	Value    gorm_types.InterfaceMap `json:"value" gorm:"type:string;size:50;not null;default:active"`
}

type Project struct {
	gorm_model.Audited
	gorm_model.Mutable
	OrganizationId uint64 `json:"organizationId" gorm:"type:bigint;size:40;not null"`
	Name           string `json:"name" gorm:"type:string;size:200;not null"`
	Description    string `json:"description" gorm:"type:string;size:400;not null"`
}

type ProjectCredential struct {
	gorm_model.Audited
	gorm_model.Mutable
	gorm_model.Organizational
	Name             string          `json:"name" gorm:"type:string;size:200;not null"`
	Key              string          `json:"key" gorm:"type:string;size:200;not null"`
	RoleDefinitionID uint64          `json:"roleDefinitionId" gorm:"column:role_definition_id;type:bigint;not null"`
	RoleSubjectType  string          `json:"roleSubjectType" gorm:"column:role_subject_type;type:varchar(32);not null"`
	RoleDefinition   *RoleDefinition `json:"roleDefinition,omitempty" gorm:"foreignKey:RoleDefinitionID;references:Id"`
}

type OrganizationCredential struct {
	gorm_model.Audited
	gorm_model.Mutable
	OrganizationId uint64 `json:"organizationId" gorm:"type:bigint;not null"`
	Name           string `json:"name" gorm:"type:string;size:200;not null"`
	Key            string `json:"key" gorm:"type:string;size:200;not null"`
}

type OAuthExternalConnect struct {
	gorm_model.Organizational
	Identifier string `json:"identifier" gorm:"type:string;size:200;not null"`
	Provider   string `json:"provider" gorm:"type:string;size:200;not null"`
	RedirectTo string `json:"redirectTo" gorm:"type:string;size:200;not null"`
}
