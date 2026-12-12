// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.
package assistant_talk_api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/rapidaai/api/assistant-api/config"
	callcontext "github.com/rapidaai/api/assistant-api/internal/callcontext"
	channel_telephony "github.com/rapidaai/api/assistant-api/internal/channel/telephony"
	configs "github.com/rapidaai/config"
	"github.com/rapidaai/pkg/commons"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mediaCallContextStore struct {
	callcontext.Store
	getCalls   atomic.Int32
	getErr     error
	claimCalls atomic.Int32
}

func (store *mediaCallContextStore) Get(context.Context, string) (*callcontext.CallContext, error) {
	store.getCalls.Add(1)
	return nil, store.getErr
}

func (store *mediaCallContextStore) Claim(context.Context, string) (*callcontext.CallContext, error) {
	store.claimCalls.Add(1)
	return nil, nil
}

// An unknown media context is rejected by Store lookup after the WebSocket handshake.
func TestCallTalkerByContextUnknownContextClosesWebSocket(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &mediaCallContextStore{getErr: errors.New("not found")}
	api := &ConversationApi{inboundDispatcher: channel_telephony.NewInboundDispatcher(channel_telephony.WithStore(store))}
	router := gin.New()
	router.GET("/v1/talk/calls/:contextId/media", api.CallTalkerByContext)
	server := httptest.NewServer(router)
	defer server.Close()

	websocketURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/v1/talk/calls/not-a-uuid/media"
	connection, response, err := websocket.DefaultDialer.Dial(websocketURL, nil)
	require.NoError(t, err)
	defer connection.Close()
	assert.Equal(t, http.StatusSwitchingProtocols, response.StatusCode)
	require.NoError(t, connection.SetReadDeadline(time.Now().Add(time.Second)))
	_, _, err = connection.ReadMessage()

	require.Error(t, err)
	assert.EqualValues(t, 1, store.getCalls.Load())
	assert.Zero(t, store.claimCalls.Load())
}

func TestCallReciever_ProviderAnswerHookSkipsAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/talk/vobiz/call/42?CustomField=v1%2Ftalk%2Fcalls%2Fctx-1%2Fmedia&StatusCallback=v1%2Ftalk%2Fcalls%2Fctx-1%2Fevents", nil)
	c.Params = gin.Params{
		{Key: "telephony", Value: "vobiz"},
		{Key: "assistantId", Value: "42"},
	}

	logger, err := commons.NewApplicationLogger()
	require.NoError(t, err)
	cfg := &config.AssistantConfig{AppConfig: configs.AppConfig{Assistant: configs.ServiceHostConfig{Public: "app.rapida.ai"}}}
	cApi := &ConversationApi{
		logger: logger,
		inboundDispatcher: channel_telephony.NewInboundDispatcher(
			channel_telephony.WithConfig(cfg),
			channel_telephony.WithLogger(logger),
		),
	}

	cApi.CallReciever(c)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `<Response><Stream`)
	assert.Contains(t, w.Body.String(), `wss://app.rapida.ai/v1/talk/calls/ctx-1/media`)
}

// A failed WebSocket handshake must not load or claim the public CallContext.
func TestCallTalkerByContextFailedUpgradeDoesNotConsumeContext(t *testing.T) {
	store := &mediaCallContextStore{}
	api := &ConversationApi{inboundDispatcher: channel_telephony.NewInboundDispatcher(channel_telephony.WithStore(store))}
	recorder := httptest.NewRecorder()
	ginContext, _ := gin.CreateTestContext(recorder)
	ginContext.Request = httptest.NewRequest(http.MethodGet, "/v1/talk/calls/"+callbackContextID+"/media", nil)
	ginContext.Params = gin.Params{{Key: "contextId", Value: callbackContextID}}

	api.CallTalkerByContext(ginContext)

	assert.Equal(t, http.StatusBadRequest, recorder.Code)
	assert.Zero(t, store.getCalls.Load())
	assert.Zero(t, store.claimCalls.Load())
}

// Public answer retries rebuild the stored Principal without depending on media claim state.
func TestAnswerByContextRestoresStoredAuthenticationAfterMediaClaim(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(false))
	require.NoError(t, err)
	storedContext := &callcontext.CallContext{
		ContextID:      callbackContextID,
		Status:         callcontext.StatusClaimed,
		AssistantID:    11,
		ConversationID: 22,
		Provider:       channel_telephony.Vobiz.String(),
	}
	require.NoError(t, storedContext.SetAuthentication(callbackProjectPrincipal(41)))
	api := &ConversationApi{
		cfg:              &config.AssistantConfig{AppConfig: configs.AppConfig{Assistant: configs.ServiceHostConfig{Public: "voice.example"}}},
		logger:           logger,
		callContextStore: &callbackCallContextStore{callContext: storedContext},
	}
	recorder := httptest.NewRecorder()
	ginContext, _ := gin.CreateTestContext(recorder)
	ginContext.Request = httptest.NewRequest(http.MethodPost, "/v1/talk/calls/"+callbackContextID+"/answer", nil)
	ginContext.Params = gin.Params{{Key: "contextId", Value: callbackContextID}}

	api.AnswerByContext(ginContext)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "wss://voice.example/v1/talk/calls/"+callbackContextID+"/media")
	assert.Contains(t, recorder.Body.String(), "https://voice.example/v1/talk/calls/"+callbackContextID+"/events")
}
