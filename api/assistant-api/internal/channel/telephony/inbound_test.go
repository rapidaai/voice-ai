package channel_telephony

import (
	"context"
	"errors"
	"testing"

	callcontext "github.com/rapidaai/api/assistant-api/internal/callcontext"
	internal_assistant_entity "github.com/rapidaai/api/assistant-api/internal/entity/assistants"
	internal_services "github.com/rapidaai/api/assistant-api/internal/services"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/commons"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const inboundTestContextID = "00000000-0000-4000-8000-000000000010"

type inboundCallContextStore struct {
	callcontext.Store
	callContext *callcontext.CallContext
	getErr      error
	claimErr    error
	getCalls    int
	claimCalls  int
}

func (store *inboundCallContextStore) Get(context.Context, string) (*callcontext.CallContext, error) {
	store.getCalls++
	return store.callContext, store.getErr
}

func (store *inboundCallContextStore) Claim(context.Context, string) (*callcontext.CallContext, error) {
	store.claimCalls++
	return store.callContext, store.claimErr
}

type inboundAssistantService struct {
	internal_services.AssistantService
	getCalls int
}

func (service *inboundAssistantService) Get(context.Context, authentication.Principal, uint64, *uint64, *internal_services.GetAssistantOption) (*internal_assistant_entity.Assistant, error) {
	service.getCalls++
	return nil, errors.New("unexpected assistant lookup")
}

// Context lookup, rather than request formatting, decides whether a continuation exists.
func TestResolveCallSessionRejectsUnknownContextThroughStore(t *testing.T) {
	store := &inboundCallContextStore{getErr: errors.New("not found")}
	dispatcher := NewInboundDispatcher(WithStore(store))

	_, _, err := dispatcher.ResolveCallSessionByContext(context.Background(), "not-a-uuid")

	require.Error(t, err)
	assert.Equal(t, 1, store.getCalls)
	assert.Zero(t, store.claimCalls)
}

// A replayed media request must lose the atomic claim before any downstream credential lookup.
func TestResolveCallSessionClaimsBeforeDownstreamLookup(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(false))
	require.NoError(t, err)
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 41},
		authentication.Tenant{OrganizationID: 1, ProjectID: 2},
		authentication.Proof{
			Method:    authentication.AuthenticationProjectCredential,
			Audience:  authentication.AudienceManagement,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "41"},
		},
		[]authentication.PermissionKey{"project.runtime.invoke"},
	)
	require.NoError(t, err)
	storedContext := &callcontext.CallContext{
		ContextID:      inboundTestContextID,
		Status:         callcontext.StatusPending,
		AssistantID:    11,
		ConversationID: 22,
		Provider:       Twilio.String(),
	}
	require.NoError(t, storedContext.SetAuthentication(principal))
	store := &inboundCallContextStore{
		callContext: storedContext,
		claimErr:    errors.New("already claimed"),
	}
	assistantService := &inboundAssistantService{}
	dispatcher := NewInboundDispatcher(
		WithLogger(logger),
		WithStore(store),
		WithAssistantService(assistantService),
	)

	_, _, err = dispatcher.ResolveCallSessionByContext(context.Background(), inboundTestContextID)

	require.Error(t, err)
	assert.Equal(t, 1, store.getCalls)
	assert.Equal(t, 1, store.claimCalls)
	assert.Zero(t, assistantService.getCalls)
}
