package internal_custom_llm_openai_compatible

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/structpb"

	testutil "github.com/rapidaai/api/integration-api/internal/caller/internal/testutil"
	internal_callers "github.com/rapidaai/api/integration-api/internal/type"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/protos"
)

func testLogger() commons.Logger {
	logger, _ := commons.NewApplicationLogger()
	return logger
}

func testAny(t *testing.T, value interface{}) *anypb.Any {
	t.Helper()
	pbValue, err := structpb.NewValue(value)
	require.NoError(t, err)
	anyValue, err := anypb.New(pbValue)
	require.NoError(t, err)
	return anyValue
}

func TestNewChatCompletionParams_UsesSetExtraFieldsForCompatibilityOptions(t *testing.T) {
	options := &internal_callers.ChatCompletionOptions{
		AIOptions: internal_callers.AIOptions{
			ModelParameter: map[string]*anypb.Any{
				modelNameOption: testAny(t, "llama3.1"),
				"model.parameters": testAny(t, map[string]interface{}{
					"temperature": 0.6,
					"top_k":       20,
					"chat_template_kwargs": map[string]interface{}{
						"enable_thinking": false,
					},
				}),
			},
		},
	}

	params := newChatCompletionParams(testLogger(), options, false)
	body, err := json.Marshal(params)
	require.NoError(t, err)

	payload := map[string]interface{}{}
	require.NoError(t, json.Unmarshal(body, &payload))
	assert.Equal(t, "llama3.1", payload["model"])
	assert.Equal(t, float64(0.6), payload["temperature"])
	assert.Equal(t, float64(20), payload["top_k"])
	chatTemplateKwargs, ok := payload["chat_template_kwargs"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, false, chatTemplateKwargs["enable_thinking"])
}

func TestConfiguredAndCustomStreamsReconnect(t *testing.T) {
	for _, configured := range []bool{false, true} {
		t.Run(fmt.Sprintf("configured=%t", configured), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/v1/chat/completions", r.URL.Path)
				var body map[string]any
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
					return
				}
				expectedModel := "custom-model"
				if configured {
					expectedModel = "provider-model"
				}
				assert.Equal(t, expectedModel, body["model"])
				w.Header().Set("Content-Type", "text/event-stream")
				_, err := io.WriteString(w, `data: {"id":"turn","choices":[{"index":0,"delta":{"role":"assistant","content":"Hello"}}]}

data: {"id":"turn","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}

data: [DONE]

`)
				assert.NoError(t, err)
			}))
			defer server.Close()
			cred := testutil.BuildCredential(map[string]string{"base_url": server.URL + "/v1"})
			var stream internal_callers.ChatStream
			if configured {
				svc := openai.NewChatCompletionService(option.WithBaseURL(server.URL + "/v1"))
				stream = NewCaller(testLogger(), cred, svc, func(p *openai.ChatCompletionNewParams) { p.Model = "provider-model" })
			} else {
				var err error
				stream, err = NewStream(testLogger(), cred)
				require.NoError(t, err)
			}
			opts := testutil.BuildChatStreamOptions(testutil.ProviderConfig{Options: map[string]any{modelNameOption: "custom-model"}})
			for range 2 {
				require.NoError(t, stream.Connect(t.Context(), nil))
				var text string
				err := stream.Chat(t.Context(), testutil.SimpleMessages(), opts, nil, func(_ string, msg *protos.Message, _ []*protos.Metric) error {
					text = strings.Join(msg.GetAssistant().GetContents(), "")
					return nil
				}, nil)
				require.NoError(t, err)
				assert.Equal(t, "Hello", text)
				require.NoError(t, stream.Close(t.Context()))
			}
		})
	}
}

func TestConfiguredStreamKeepsAllParallelToolCalls(t *testing.T) {
	const start = `{"id":"turn","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"first","type":"function","function":{"name":"weather","arguments":"{\"city\":"}},{"index":1,"id":"second","type":"function","function":{"name":"clock","arguments":"{\"city\":"}}]}}]}`
	const args = `{"tool_calls":[{"index":0,"function":{"arguments":"\"Delhi\"}"}},{"index":1,"function":{"arguments":"\"Mumbai\"}"}}]}`
	const usage = `{"id":"turn","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":20,"total_tokens":30}}`
	for _, tt := range []struct {
		name   string
		chunks []string
	}{
		{"separate finish", []string{`{"id":"turn","choices":[{"index":0,"delta":` + args + `}]}`, `{"id":"turn","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`}},
		{"finish with last arguments", []string{`{"id":"turn","choices":[{"index":0,"delta":` + args + `,"finish_reason":"tool_calls"}]}`}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				chunks := append([]string{start}, tt.chunks...)
				chunks = append(chunks, usage, "[DONE]")
				_, err := io.WriteString(w, "data: "+strings.Join(chunks, "\n\ndata: ")+"\n\n")
				assert.NoError(t, err)
			}))
			defer server.Close()
			completions := openai.NewChatCompletionService(option.WithBaseURL(server.URL))
			stream := NewCaller(testLogger(), nil, completions, nil)
			opts := testutil.BuildChatStreamOptions(testutil.ProviderConfig{Options: map[string]any{"model.parallel_tool_calls": true}})
			var tools []*protos.ToolCall
			err := stream.Chat(t.Context(), testutil.SimpleMessages(), opts, nil, func(_ string, msg *protos.Message, _ []*protos.Metric) error {
				tools = msg.GetAssistant().GetToolCalls()
				return nil
			}, nil)
			require.NoError(t, err)
			require.Len(t, tools, 2)
			for i, want := range []struct{ id, name, args string }{
				{"first", "weather", `{"city":"Delhi"}`},
				{"second", "clock", `{"city":"Mumbai"}`},
			} {
				assert.Equal(t, functionToolType, tools[i].GetType())
				assert.Equal(t, want.id, tools[i].GetId())
				assert.Equal(t, want.name, tools[i].GetFunction().GetName())
				assert.JSONEq(t, want.args, tools[i].GetFunction().GetArguments())
			}
		})
	}
}
