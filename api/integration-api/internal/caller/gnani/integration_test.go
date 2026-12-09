package gnani_test

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	callers "github.com/rapidaai/api/integration-api/internal/caller"
	testutil "github.com/rapidaai/api/integration-api/internal/caller/internal/testutil"
	types "github.com/rapidaai/api/integration-api/internal/type"
	"github.com/rapidaai/protos"
)

func TestIntegrationEvon(t *testing.T) {
	cfg := testutil.LoadConfig(t).ChatProvider(t, "gnani")
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	// Leave a full interval between requests on the one-request-per-second developer tier.
	waitForQuota := func() {
		t.Helper()
		select {
		case <-time.After(1250 * time.Millisecond):
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	credential := testutil.BuildCredential(cfg.Credential)
	logger := testutil.NewTestLogger()
	verify, err := callers.GetVerifier(logger, "gnani", credential)
	require.NoError(t, err)
	_, err = verify.CredentialVerifier(ctx, nil)
	require.NoError(t, err)

	chat, err := callers.GetChat(logger, "gnani", credential, nil)
	require.NoError(t, err)
	opts := testutil.BuildChatOptions(cfg)
	msgs := []*protos.Message{{Role: "user", Message: &protos.Message_User{
		User: &protos.UserMessage{Content: "What is the capital of France? Answer in one word."},
	}}}
	waitForQuota()
	reply, metrics, err := chat.ChatComplete(ctx, msgs, opts)
	require.NoError(t, err)
	assert.Contains(t, strings.ToLower(strings.Join(reply.GetAssistant().GetContents(), "")), "paris")
	requireTokenUsage(t, metrics)

	stream, err := callers.GetChatStream(logger, "gnani", credential, nil)
	require.NoError(t, err)
	require.NoError(t, stream.Connect(ctx, nil))
	defer func() { assert.NoError(t, stream.Close(ctx)) }()
	sopts := testutil.BuildChatStreamOptions(cfg)
	var text strings.Builder
	var final *protos.Message
	waitForQuota()
	err = stream.Chat(ctx, msgs, sopts, func(_ string, part *protos.Message) error {
		text.WriteString(strings.Join(part.GetAssistant().GetContents(), ""))
		return nil
	}, func(_ string, msg *protos.Message, metrics []*protos.Metric) error {
		final = msg
		requireTokenUsage(t, metrics)
		return nil
	}, nil)
	require.NoError(t, err)
	assert.Contains(t, strings.ToLower(text.String()), "paris")
	assert.Equal(t, text.String(), strings.Join(final.GetAssistant().GetContents(), ""))

	msgs[0].GetUser().Content = "Use get_weather to get the temperature in Delhi."
	if cfg.Options == nil {
		cfg.Options = map[string]any{}
	}
	cfg.Options["model.tool_choice"] = "required"
	sopts = testutil.BuildChatStreamOptions(cfg)
	sopts.ToolDefinitions = []*types.ToolDefinition{
		{Type: "function", Function: &types.FunctionDefinition{Name: "get_weather",
			Parameters: &types.FunctionParameter{Type: "object", Required: []string{"city"}, Properties: map[string]types.FunctionParameterProperty{"city": {Type: "string"}}},
		}},
	}
	var toolReply *protos.Message
	waitForQuota()
	err = stream.Chat(ctx, msgs, sopts, nil, func(_ string, msg *protos.Message, metrics []*protos.Metric) error {
		toolReply = msg
		requireTokenUsage(t, metrics)
		return nil
	}, nil)
	require.NoError(t, err)
	tools := toolReply.GetAssistant().GetToolCalls()
	require.Len(t, tools, 1)
	assert.NotEmpty(t, tools[0].GetId())
	assert.Equal(t, "get_weather", tools[0].GetFunction().GetName())
	var arguments struct{ City string }
	require.NoError(t, json.Unmarshal([]byte(tools[0].GetFunction().GetArguments()), &arguments))
	assert.Equal(t, "delhi", strings.ToLower(arguments.City))
	history := []*protos.Message{msgs[0], toolReply, {Role: "tool", Message: &protos.Message_Tool{
		Tool: &protos.ToolMessage{Tools: []*protos.ToolMessage_Tool{{Id: tools[0].GetId(), Name: "get_weather", Content: `{"temperature_c":31.75}`}}},
	}}}
	waitForQuota()
	reply, metrics, err = chat.ChatComplete(ctx, history, opts)
	require.NoError(t, err)
	assert.Contains(t, strings.Join(reply.GetAssistant().GetContents(), ""), "31.75")
	requireTokenUsage(t, metrics)
}

func requireTokenUsage(t *testing.T, metrics []*protos.Metric) {
	t.Helper()
	for _, metric := range metrics {
		if metric.GetName() == "total_token" {
			total, err := strconv.Atoi(metric.GetValue())
			require.NoError(t, err)
			require.Positive(t, total)
			return
		}
	}
	t.Fatal("missing total token usage")
}
