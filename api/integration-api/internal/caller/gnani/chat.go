// Rapida – Open Source Voice AI Orchestration Platform
// Copyright (C) 2023-2025 Prashant Srivastav <prashant@rapida.ai>
// Licensed under a modified GPL-2.0. See the LICENSE file for details.

package gnani

import (
	"context"
	"fmt"

	internal_caller_metrics "github.com/rapidaai/api/integration-api/internal/caller/metrics"
	internal_callers "github.com/rapidaai/api/integration-api/internal/type"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
)

func (c *caller) ChatComplete(
	ctx context.Context,
	allMessages []*protos.Message,
	options *internal_callers.ChatCompletionOptions,
) (*protos.Message, []*protos.Metric, error) {
	var requestID uint64
	if options != nil {
		requestID = options.RequestId
	}
	metrics := internal_caller_metrics.NewMetricBuilder(requestID)
	metrics.OnStart()
	if options == nil {
		return nil, metrics.OnFailure().Build(), fmt.Errorf("gnani: chat options are required")
	}

	llmRequest := newChatCompletionParams(c.logger, options, false)
	llmRequest.Messages = buildHistory(allMessages)
	if options.PreHook != nil {
		options.PreHook(utils.ToJson(llmRequest))
	}

	// Unary callers have no Close method, so release their idle pool on return.
	defer c.httpClient.CloseIdleConnections()
	resp, err := c.completions.New(ctx, llmRequest)
	if err != nil {
		c.logger.Errorf("gnani: request failed: %v", err)
		failure := metrics.OnFailure().Build()
		payload := map[string]interface{}{"error": err}
		if resp != nil {
			payload["result"] = resp
		}
		if options.PostHook != nil {
			options.PostHook(payload, failure)
		}
		return nil, failure, err
	}

	assistantMsg := &protos.AssistantMessage{
		Contents:  make([]string, 0),
		ToolCalls: make([]*protos.ToolCall, 0),
	}
	for _, choice := range resp.Choices {
		if choice.Message.Content != "" {
			assistantMsg.Contents = append(assistantMsg.Contents, choice.Message.Content)
		}
		for _, tool := range choice.Message.ToolCalls {
			if tool.Type != toolTypeFunction {
				continue
			}
			assistantMsg.ToolCalls = append(assistantMsg.ToolCalls, &protos.ToolCall{
				Id:   tool.ID,
				Type: string(tool.Type),
				Function: &protos.FunctionCall{
					Name:      tool.Function.Name,
					Arguments: tool.Function.Arguments,
				},
			})
		}
	}

	protoMsg := &protos.Message{
		Role: chatRoleAssistant,
		Message: &protos.Message_Assistant{
			Assistant: assistantMsg,
		},
	}

	metrics.OnAddMetrics(completionUsageMetrics(resp.Usage)...)
	success := metrics.OnSuccess().Build()
	if options.PostHook != nil {
		options.PostHook(map[string]interface{}{"result": resp}, success)
	}
	return protoMsg, success, nil
}
