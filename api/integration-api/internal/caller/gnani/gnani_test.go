package gnani

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	openai "github.com/openai/openai-go/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	testutil "github.com/rapidaai/api/integration-api/internal/caller/internal/testutil"
	"github.com/rapidaai/protos"
)

const testAPIKey = "test-key"

func writeResponse(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	_, err := io.WriteString(w, body)
	assert.NoError(t, err)
}

func testCaller(t *testing.T, endpoint, key string) Caller {
	t.Helper()
	c, err := newCaller(testutil.NewTestLogger(), testutil.BuildCredential(map[string]string{"key": key}), endpoint)
	require.NoError(t, err)
	return c
}

func TestEvonRequest(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "http://invalid.example")
	t.Setenv("OPENAI_CUSTOM_HEADERS", "X-Other-Provider: private")
	credential := testutil.BuildCredential(map[string]string{
		"key": testAPIKey, "base_url": "http://invalid.example",
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/chat/completions", r.URL.Path)
		assert.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
		assert.Empty(t, r.Header.Get("X-Other-Provider"))
		var body map[string]any
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
			return
		}
		assert.NotContains(t, body, "id")
		assert.Equal(t, "evon-v3.5", body["model"])
		if _, verifying := body["max_tokens"]; verifying {
			assert.Equal(t, 1.0, body["max_tokens"])
			assert.Equal(t, "none", body["reasoning_effort"])
		} else {
			assert.Equal(t, "high", body["reasoning_effort"])
			assert.Equal(t, 0.4, body["temperature"])
		}
		w.Header().Set("Content-Type", "application/json")
		writeResponse(t, w, `{"choices":[{"message":{"role":"assistant","content":"Bengaluru"},"finish_reason":"stop","index":0}],"usage":{"prompt_tokens":6,"completion_tokens":2,"total_tokens":8}}`)
	}))
	defer server.Close()
	c, err := newCaller(testutil.NewTestLogger(), credential, server.URL+"/v1")
	require.NoError(t, err)
	_, err = c.CredentialVerifier(t.Context(), nil)
	require.NoError(t, err)
	opts := testutil.BuildChatOptions(testutil.ProviderConfig{Options: map[string]any{
		"model.id": "gnani/evon-v3.5", "model.reasoning_effort": "high", "model.temperature": 0.4,
	}})
	msg, metrics, err := c.ChatComplete(t.Context(), testutil.SimpleMessages(), opts)
	require.NoError(t, err)
	assert.Equal(t, []string{"Bengaluru"}, msg.GetAssistant().GetContents())
	assert.Equal(t, "8", metricValues(metrics)["total_token"])
}

func TestEvonFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		writeResponse(t, w, `{"error":{"message":"Invalid API key","type":"authentication_error"}}`)
	}))
	defer server.Close()
	c := testCaller(t, server.URL, "invalid")
	_, err := c.CredentialVerifier(t.Context(), nil)
	var apiErr *openai.Error
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusUnauthorized, apiErr.StatusCode)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var callbackErr error
	err = c.Chat(ctx, testutil.SimpleMessages(), testutil.BuildChatStreamOptions(testutil.ProviderConfig{}), nil, nil, func(_ string, err error) { callbackErr = err })
	assert.ErrorIs(t, err, context.Canceled)
	assert.ErrorIs(t, callbackErr, context.Canceled)
}

func metricValues(metrics []*protos.Metric) map[string]string {
	values := make(map[string]string, len(metrics))
	for _, metric := range metrics {
		values[metric.GetName()] = metric.GetValue()
	}
	return values
}

func TestEvonCancelsActiveStream(t *testing.T) {
	closed := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(closed)
		w.Header().Set("Content-Type", "text/event-stream")
		writeResponse(t, w, "data: "+`{"id":"turn","choices":[{"index":0,"delta":{"role":"assistant","content":"Hello"}}]}`+"\n\n")
		if !assert.NoError(t, http.NewResponseController(w).Flush()) {
			return
		}
		<-r.Context().Done()
	}))
	defer server.Close()
	c := testCaller(t, server.URL, testAPIKey)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var callbackErr error
	var text, finished bool
	err := c.Chat(ctx, testutil.SimpleMessages(), testutil.BuildChatStreamOptions(testutil.ProviderConfig{}),
		func(_ string, delta *protos.Message) error {
			text = strings.Join(delta.GetAssistant().GetContents(), "") == "Hello"
			cancel()
			return nil
		},
		func(string, *protos.Message, []*protos.Metric) error { finished = true; return nil },
		func(_ string, err error) { callbackErr = err },
	)
	assert.True(t, text)
	assert.False(t, finished)
	assert.ErrorIs(t, err, context.Canceled)
	assert.ErrorIs(t, callbackErr, context.Canceled)
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("provider request still active after cancellation")
	}
}

func TestEvonRefusesRedirects(t *testing.T) {
	var followed atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		followed.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", target.URL)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTemporaryRedirect)
		writeResponse(t, w, "{}")
	}))
	defer redirect.Close()
	c := testCaller(t, redirect.URL, testAPIKey)
	_, err := c.CredentialVerifier(t.Context(), nil)
	require.Error(t, err)
	_, _, err = c.ChatComplete(t.Context(), testutil.SimpleMessages(), testutil.BuildChatOptions(testutil.ProviderConfig{}))
	require.Error(t, err)
	assert.Zero(t, followed.Load())
}

func TestEvonRejectsIncompleteStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		writeResponse(t, w, "data: "+`{"id":"turn","choices":[{"index":0,"delta":{"role":"assistant","content":"partial"}}]}`+"\n\n")
	}))
	defer server.Close()
	c := testCaller(t, server.URL, testAPIKey)
	var failure error
	var final bool
	err := c.Chat(t.Context(), testutil.SimpleMessages(), testutil.BuildChatStreamOptions(testutil.ProviderConfig{}), nil,
		func(string, *protos.Message, []*protos.Metric) error { final = true; return nil },
		func(_ string, err error) { failure = err },
	)
	assert.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assert.ErrorIs(t, failure, io.ErrUnexpectedEOF)
	assert.False(t, final)
}
