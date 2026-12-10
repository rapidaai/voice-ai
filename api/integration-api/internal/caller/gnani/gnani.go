// Package gnani provides Rapida chat and credential verification for Evon.
package gnani

import (
	"context"
	"errors"
	"net/http"
	"time"

	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	compatible "github.com/rapidaai/api/integration-api/internal/caller/custom_llm/openai_compatible"
	openaicommon "github.com/rapidaai/api/integration-api/internal/caller/openai/common"
	types "github.com/rapidaai/api/integration-api/internal/type"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/protos"
)

const (
	baseURL = "https://api.vachana.ai/v1"
	model   = "evon-v3.5"
)

// Caller supports the chat and credential operations available for Evon.
type Caller interface {
	types.Chat
	types.ChatStream
	types.Verifier
}

type caller struct {
	*compatible.Caller
	completions openai.ChatCompletionService
}

// New uses the project's Gnani credential with the provider's chat endpoint.
func New(logger commons.Logger, credential *protos.Credential) (Caller, error) {
	return newCaller(logger, credential, baseURL)
}

func newCaller(logger commons.Logger, credential *protos.Credential, endpoint string) (Caller, error) {
	key, err := openaicommon.ResolveAPIKey(credential)
	if err != nil {
		return nil, err
	}
	completions := openai.NewChatCompletionService(
		option.WithBaseURL(endpoint),
		option.WithHTTPClient(&http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return errors.New("gnani: refusing redirect from the chat endpoint")
		}}),
		option.WithAPIKey(key),
		option.WithMaxRetries(0),
		option.WithRequestTimeout(time.Minute),
	)
	return &caller{
		Caller:      compatible.NewCaller(logger, credential, completions, prepareRequest),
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
		request.ReasoningEffort = "none"
	}
}

func (c *caller) CredentialVerifier(ctx context.Context, _ *types.CredentialVerifierOptions) (*string, error) {
	// Gnani only exposes chat completions, so verify the key with a one-token request.
	_, err := c.completions.New(ctx, openai.ChatCompletionNewParams{
		Model:           model,
		Messages:        []openai.ChatCompletionMessageParamUnion{openai.UserMessage("Reply OK.")},
		MaxTokens:       openai.Int(1),
		ReasoningEffort: "none",
	})
	return nil, err
}
