// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.
package assistant_talk_api

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	internal_adapter "github.com/rapidaai/api/assistant-api/internal/adapters"
	channel_pipeline "github.com/rapidaai/api/assistant-api/internal/channel/pipeline"
	channel_telephony "github.com/rapidaai/api/assistant-api/internal/channel/telephony"
	"github.com/rapidaai/api/assistant-api/internal/observability"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	"github.com/rapidaai/pkg/utils"
)

// CallReciever handles incoming calls for the given assistant.
// Thin controller — business logic delegated to pipeline's handleCallReceived.
func (cApi *ConversationApi) CallReciever(c *gin.Context) {
	provider := c.Param("telephony")
	if c.Query("CustomField") != "" {
		callInfo, err := cApi.inboundDispatcher.ReceiveCall(c, provider)
		if err != nil {
			cApi.logger.Errorf("failed to handle provider answer hook: %v", err)
			c.JSON(http.StatusBadRequest, gin.H{"error": "Unable to answer call"})
			return
		}
		if callInfo == nil {
			return
		}
	}

	iAuth, ok := middleware_authentication.Principal(c.Request.Context())
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "valid authentication is required"})
		return
	}

	assistantID := c.Param("assistantId")
	if assistantID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid assistant ID"})
		return
	}
	assistantId, err := utils.StringToUint64(assistantID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid assistant ID"})
		return
	}

	observer := cApi.Observability(c, iAuth, observability.WithGracePeriod())
	defer observer.Close(context.Background())

	// Pipeline handles: create conversation, answer provider, emit events
	result := cApi.channelPipeline.Run(c, channel_pipeline.CallReceivedPipeline{
		ID:          uuid.NewString(),
		Provider:    provider,
		Auth:        iAuth,
		AssistantID: assistantId,
		GinContext:  c,
		Observer:    observer,
	})
	if result.Error != nil {
		cApi.logger.Errorf("failed to handle inbound call: %v", result.Error)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unable to initiate talker"})
	}
}

// CallTalkerByContext resolves CallContext authentication and starts media streaming.
func (cApi *ConversationApi) CallTalkerByContext(c *gin.Context) {
	contextID := c.Param("contextId")

	upgrader := websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 1024, CheckOrigin: func(r *http.Request) bool { return true }}
	ws, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	callContext, vaultCredential, err := cApi.inboundDispatcher.ResolveCallSessionByContext(c, contextID)
	if err != nil {
		_ = ws.Close()
		return
	}
	auth, err := callContext.ToAuthentication()
	if err != nil {
		_ = ws.Close()
		return
	}
	observer := cApi.Observability(c, auth, observability.WithGracePeriod())
	defer observer.Close(context.Background())

	streamer, err := channel_telephony.Telephony(callContext.Provider).NewStreamer(
		cApi.logger,
		callContext,
		vaultCredential,
		channel_telephony.WithWebSocketStreamer(ws),
		channel_telephony.WithObserver(observer),
	)
	if err != nil {
		cApi.logger.Errorf("failed to create streamer for context %s: %v", contextID, err)
		return
	}
	talker, err := internal_adapter.New(
		internal_adapter.WithSource(utils.PhoneCall),
		internal_adapter.WithContext(c),
		internal_adapter.WithConfig(cApi.cfg),
		internal_adapter.WithRapidaClient(cApi.rapidaClient),
		internal_adapter.WithLogger(cApi.logger),
		internal_adapter.WithPostgres(cApi.postgres),
		internal_adapter.WithOpenSearch(cApi.opensearch),
		internal_adapter.WithRedis(cApi.redis),
		internal_adapter.WithStorage(cApi.storage),
		internal_adapter.WithStreamer(streamer),
		internal_adapter.WithObserver(observer),
	)
	if err != nil {
		cApi.logger.Errorf("failed to create talker for context %s: %v", contextID, err)
		return
	}

	result := cApi.channelPipeline.Run(c, channel_pipeline.SessionConnectedPipeline{
		ID:          contextID,
		ContextID:   contextID,
		CallContext: callContext,
		Talker:      talker,
		Observer:    observer,
	})
	if result != nil && result.Error != nil {
		cApi.logger.Errorf("talk failed for context %s: %v", contextID, result.Error)
	}
}

// AnswerByContext returns the provider answer for an existing outbound call.
func (cApi *ConversationApi) AnswerByContext(c *gin.Context) {
	contextID := c.Param("contextId")
	callContext, err := cApi.callContextStore.Get(c.Request.Context(), contextID)
	if err != nil || callContext == nil || callContext.Provider != channel_telephony.Vobiz.String() {
		c.Status(http.StatusBadRequest)
		return
	}
	auth, err := callContext.ToAuthentication()
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	c.Set("contextId", contextID)
	provider, err := channel_telephony.GetTelephony(channel_telephony.Vobiz, cApi.cfg, cApi.logger, channel_telephony.TelephonyOption{})
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if err := provider.InboundCall(c, auth, callContext.AssistantID, callContext.CallerNumber, callContext.ConversationID); err != nil {
		c.Status(http.StatusServiceUnavailable)
	}
}
