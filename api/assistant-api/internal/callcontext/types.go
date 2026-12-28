// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_callcontext

import (
	"time"

	"github.com/rapidaai/pkg/authentication"
	pkg_errors "github.com/rapidaai/pkg/errors"
	gorm_generator "github.com/rapidaai/pkg/models/gorm/generators"
	"gorm.io/gorm"
)

// Call context status constants.
//
//	PENDING → CLAIMED
//
// Save creates with PENDING. Claim transitions to CLAIMED when the media path
// consumes the context (typically at session establishment). Get reads
// regardless of status, since async callbacks may arrive after claim.
const (
	StatusPending   = "pending"   // Context created, awaiting media-path consumption
	StatusClaimed   = "claimed"   // Context consumed (media-path bound, or call ended unclaimed)
	StatusCompleted = "completed" // Provider reported a terminal completed state
	StatusFailed    = "failed"    // Provider reported terminal failure before media claim
	StatusCancelled = "cancelled" // Provider reported terminal cancellation before media claim
)

const (
	CallStatusNew       = "new"
	CallStatusInitiated = "initiated"
	CallStatusRinging   = "ringing"
	CallStatusAnswered  = "answered"
	CallStatusFailed    = "failed"
	CallStatusCompleted = "completed"
	CallStatusCancelled = "cancelled"
)

// CallContext holds all the information needed to resolve a call session.
// It bridges the gap between the HTTP call-setup request (inbound webhook or outbound gRPC)
// and the AudioSocket/WebSocket connection that follows.
//
// Stored in Postgres (call_contexts table). The status field provides atomic
// claiming: only one caller can transition pending→claimed.
type CallContext struct {
	Id             uint64                 `json:"id" gorm:"type:bigint;primaryKey;<-:create"`
	ContextID      string                 `json:"contextId" gorm:"column:context_id;type:varchar(36);not null;uniqueIndex"`
	Status         string                 `json:"status" gorm:"column:status;type:varchar(20);not null;default:pending"`
	AssistantID    uint64                 `json:"assistantId" gorm:"column:assistant_id;type:bigint;not null"`
	ConversationID uint64                 `json:"conversationId" gorm:"column:conversation_id;type:bigint;not null"`
	ProjectID      uint64                 `json:"projectId" gorm:"column:project_id;type:bigint;not null;default:0"`
	OrganizationID uint64                 `json:"organizationId" gorm:"column:organization_id;type:bigint;not null;default:0"`
	AuthType       string                 `json:"authType" gorm:"column:auth_type;type:varchar(50);not null;default:''"`
	AuthUserID     *uint64                `json:"authUserId,omitempty" gorm:"column:auth_user_id;type:bigint"`
	AuthActorType  *string                `json:"authActorType,omitempty" gorm:"column:auth_actor_type;type:varchar(50)"`
	AuthActorID    *uint64                `json:"authActorId,omitempty" gorm:"column:auth_actor_id;type:bigint"`
	AuthPrincipal  *authPrincipalSnapshot `json:"-" gorm:"column:auth_principal;type:jsonb;serializer:json"`
	Provider       string                 `json:"provider" gorm:"column:provider;type:varchar(50);not null;default:''"`
	Direction      string                 `json:"direction" gorm:"column:direction;type:varchar(20);not null;default:''"`
	CallerNumber   string                 `json:"callerNumber" gorm:"column:caller_number;type:varchar(50);not null;default:''"`
	FromNumber     string                 `json:"fromNumber" gorm:"column:from_number;type:varchar(50);not null;default:''"`
	CreatedDate    time.Time              `json:"createdDate" gorm:"type:timestamp;not null;default:NOW();<-:create"`
	UpdatedDate    time.Time              `json:"updatedDate" gorm:"type:timestamp;default:null"`

	// AssistantProviderId is the version identifier for the assistant provider.
	AssistantProviderId uint64 `json:"assistantProviderId" gorm:"column:assistant_provider_id;type:bigint;not null;default:0"`

	// ChannelUUID is the provider-specific call identifier (Twilio CallSid, Vonage UUID,
	// Asterisk channel ID, SIP Call-ID, etc.).
	ChannelUUID        string `json:"channelUuid" gorm:"column:channel_uuid;type:varchar(200);not null;default:''"`
	CallStatus         string `json:"callStatus" gorm:"column:call_status;type:varchar(30);not null;default:''"`
	CallError          string `json:"callError" gorm:"column:call_error;type:text;not null;default:''"`
	FailureClass       string `json:"failureClass" gorm:"column:failure_class;type:varchar(80);not null;default:''"`
	FailureReason      string `json:"failureReason" gorm:"column:failure_reason;type:text;not null;default:''"`
	DisconnectReason   string `json:"disconnectReason" gorm:"column:disconnect_reason;type:varchar(120);not null;default:''"`
	Retryable          bool   `json:"retryable" gorm:"column:retryable;type:boolean;not null;default:false"`
	ProviderStatusCode int    `json:"providerStatusCode" gorm:"column:provider_status_code;type:int;not null;default:0"`
}

type authPrincipalSnapshot struct {
	Version     uint8                 `json:"version"`
	Subject     authPrincipalIdentity `json:"subject"`
	Actor       *authPrincipalActor   `json:"actor,omitempty"`
	Tenant      authPrincipalTenant   `json:"tenant"`
	Proof       authPrincipalProof    `json:"proof"`
	Authorities []string              `json:"authorities"`
}

type authPrincipalIdentity struct {
	Type   string `json:"type"`
	ID     uint64 `json:"id"`
	Issuer string `json:"issuer"`
}

type authPrincipalActor struct {
	ID     uint64 `json:"id"`
	Issuer string `json:"issuer"`
}

type authPrincipalTenant struct {
	OrganizationID uint64 `json:"organizationId"`
	ProjectID      uint64 `json:"projectId"`
}

type authPrincipalProof struct {
	Method    string                      `json:"method"`
	Audience  string                      `json:"audience"`
	Reference authPrincipalProofReference `json:"reference"`
}

type authPrincipalProofReference struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

func (CallContext) TableName() string {
	return "call_contexts"
}

func (cc *CallContext) BeforeCreate(tx *gorm.DB) (err error) {
	if cc.Id <= 0 {
		cc.Id = gorm_generator.ID()
	}
	if cc.CreatedDate.IsZero() {
		cc.CreatedDate = time.Now()
	}
	return nil
}

func (cc *CallContext) SetAuthentication(auth authentication.Principal) error {
	if auth.Subject().ID == 0 {
		return pkg_errors.AuthenticationPrincipalInvalidError{}
	}
	subject := auth.Subject()
	tenant := auth.Tenant()
	proof := auth.Proof()
	cc.OrganizationID = tenant.OrganizationID
	cc.ProjectID = tenant.ProjectID
	authorities := make([]string, 0, len(auth.Authorities()))
	for _, authority := range auth.Authorities() {
		authorities = append(authorities, string(authority))
	}
	cc.AuthPrincipal = &authPrincipalSnapshot{
		Version: 1,
		Subject: authPrincipalIdentity{Type: string(subject.Type), ID: subject.ID, Issuer: subject.Issuer},
		Tenant:  authPrincipalTenant{OrganizationID: tenant.OrganizationID, ProjectID: tenant.ProjectID},
		Proof: authPrincipalProof{
			Method:   string(proof.Method),
			Audience: string(proof.Audience),
			Reference: authPrincipalProofReference{
				Type: string(proof.Reference.Type), Value: proof.Reference.Value,
			},
		},
		Authorities: authorities,
	}
	if actor, delegated := auth.Actor(); delegated {
		cc.AuthPrincipal.Actor = &authPrincipalActor{ID: actor.ID, Issuer: actor.Issuer}
	}
	cc.AuthType = ""
	cc.AuthUserID = nil
	cc.AuthActorType = nil
	cc.AuthActorID = nil
	return nil
}

func (cc *CallContext) ToAuthentication() (authentication.Principal, error) {
	if cc == nil || cc.AuthPrincipal == nil || cc.AuthPrincipal.Version != 1 ||
		cc.AuthPrincipal.Tenant.OrganizationID != cc.OrganizationID || cc.AuthPrincipal.Tenant.ProjectID != cc.ProjectID {
		return authentication.Principal{}, pkg_errors.AuthenticationPrincipalInvalidError{}
	}
	authorities := make([]authentication.PermissionKey, 0, len(cc.AuthPrincipal.Authorities))
	for _, authority := range cc.AuthPrincipal.Authorities {
		authorities = append(authorities, authentication.PermissionKey(authority))
	}
	subject := authentication.Identity{
		Type: authentication.IdentityType(cc.AuthPrincipal.Subject.Type), ID: cc.AuthPrincipal.Subject.ID, Issuer: cc.AuthPrincipal.Subject.Issuer,
	}
	tenant := authentication.Tenant{OrganizationID: cc.OrganizationID, ProjectID: cc.ProjectID}
	proof := authentication.Proof{
		Method:   authentication.AuthenticationMethod(cc.AuthPrincipal.Proof.Method),
		Audience: authentication.Audience(cc.AuthPrincipal.Proof.Audience),
		Reference: authentication.ProofReference{
			Type:  authentication.ProofReferenceType(cc.AuthPrincipal.Proof.Reference.Type),
			Value: cc.AuthPrincipal.Proof.Reference.Value,
		},
	}
	if cc.AuthPrincipal.Actor != nil {
		return authentication.NewDelegatedPrincipal(subject, authentication.ServiceActor{
			ID: cc.AuthPrincipal.Actor.ID, Issuer: cc.AuthPrincipal.Actor.Issuer,
		}, tenant, proof, authorities)
	}
	return authentication.NewDirectPrincipal(subject, tenant, proof, authorities)
}
