// Package gnani provides Rapida chat and credential verification for Evon.
package gnani

import (
	"context"
	"errors"
	"net/http"
	"time"

	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	openaicommon "github.com/rapidaai/api/integration-api/internal/caller/openai/common"
	types "github.com/rapidaai/api/integration-api/internal/type"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/protos"
)

const (
	baseURL           = "https://api.vachana.ai/v1"
	model             = "evon-v3.5"
	chatRoleAssistant = "assistant"
	chatRoleUser      = "user"
	toolTypeFunction  = "function"
	optionNone        = "none"
)

// Caller supports the chat and credential operations available for Evon.
type Caller interface {
	types.Chat
	types.ChatStream
	types.Verifier
}

type caller struct {
	logger      commons.Logger
	credential  *protos.Credential
	httpClient  *http.Client
	completions openai.ChatCompletionService
}

// NewChat creates a native Evon chat caller.
func NewChat(logger commons.Logger, credential *protos.Credential) (types.Chat, error) {
	return newCaller(logger, credential, baseURL)
}

// NewChatStream creates a native Evon streaming caller.
func NewChatStream(logger commons.Logger, credential *protos.Credential) (types.ChatStream, error) {
	return newCaller(logger, credential, baseURL)
}

// NewVerifier creates an Evon credential verifier.
func NewVerifier(logger commons.Logger, credential *protos.Credential) (types.Verifier, error) {
	return newCaller(logger, credential, baseURL)
}

func newCaller(logger commons.Logger, credential *protos.Credential, endpoint string) (*caller, error) {
	key, err := openaicommon.ResolveAPIKey(credential)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true}
	if defaultTransport, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = defaultTransport.Clone()
	}
	httpClient := &http.Client{Transport: transport, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return errors.New("gnani: refusing redirect from the chat endpoint")
	}}
	completions := openai.NewChatCompletionService(
		option.WithBaseURL(endpoint),
		option.WithHTTPClient(httpClient),
		option.WithAPIKey(key),
		option.WithMaxRetries(0),
		option.WithRequestTimeout(time.Minute),
	)
	return &caller{
		logger: logger, credential: credential, httpClient: httpClient,
		completions: completions,
	}, nil
}

func prepareRequest(request *openai.ChatCompletionNewParams) {
	// model.id selects the UI catalog entry. Gnani refuses id on the wire.
	delete(request.ExtraFields(), "id")
	if request.Model == "" {
		request.Model = model
	}
	if request.ReasoningEffort == "" {
		request.ReasoningEffort = optionNone
	}
}

func (c *caller) CredentialVerifier(ctx context.Context, _ *types.CredentialVerifierOptions) (*string, error) {
	// A verifier is request-scoped and has no Close method.
	defer c.httpClient.CloseIdleConnections()
	// Gnani only exposes chat completions, so verify the key with a one-token request.
	_, err := c.completions.New(ctx, openai.ChatCompletionNewParams{
		Model:           model,
		Messages:        []openai.ChatCompletionMessageParamUnion{openai.UserMessage("Reply OK.")},
		MaxTokens:       openai.Int(1),
		ReasoningEffort: optionNone,
	})
	return nil, err
}
