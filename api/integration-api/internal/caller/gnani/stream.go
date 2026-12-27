// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package gnani

import (
	"context"
	"fmt"
	"io"
	"time"

	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/packages/ssestream"

	internal_caller_metrics "github.com/rapidaai/api/integration-api/internal/caller/metrics"
	internal_callers "github.com/rapidaai/api/integration-api/internal/type"
	type_enums "github.com/rapidaai/pkg/types/enums"
	"github.com/rapidaai/pkg/utils"
	protos "github.com/rapidaai/protos"
)

func (s *caller) handleStreamFailure(
	requestID string,
	options *internal_callers.ChatStreamCompletionOptions,
	metrics *internal_caller_metrics.MetricBuilder,
	err error,
	result interface{},
	onError func(string, error),
) error {
	failure := metrics.OnFailure().Build()
	if options != nil && options.PostHook != nil {
		payload := map[string]interface{}{"error": err}
		if result != nil {
			payload["result"] = result
		}
		options.PostHook(payload, failure)
	}
	if onError != nil {
		onError(requestID, err)
	}
	return err
}

func (s *caller) Connect(ctx context.Context, _ *protos.StreamChatConfiguration) error {
	return ctx.Err()
}

func (s *caller) GetCredential() *protos.Credential { return s.credential }

func (s *caller) Close(_ context.Context) error {
	s.httpClient.CloseIdleConnections()
	return nil
}

func (s *caller) Chat(
	ctx context.Context,
	allMessages []*protos.Message,
	options *internal_callers.ChatStreamCompletionOptions,
	onStream func(string, *protos.Message) error,
	onMetrics func(string, *protos.Message, []*protos.Metric) error,
	onError func(string, error),
) error {
	requestID := ""
	if options != nil && options.Request != nil {
		requestID = options.Request.GetRequestId()
	}

	var metricID uint64
	if options != nil {
		metricID = options.RequestId
	}
	metrics := internal_caller_metrics.NewMetricBuilder(metricID)
	metrics.OnStart()

	if options == nil {
		return s.handleStreamFailure(requestID, options, metrics, fmt.Errorf("gnani: stream options are required"), nil, onError)
	}
	if err := s.Connect(ctx, nil); err != nil {
		return s.handleStreamFailure(requestID, options, metrics, err, nil, onError)
	}

	start := time.Now()

	streamOptions := newChatCompletionParams(s.logger, &internal_callers.ChatCompletionOptions{
		AIOptions:       options.AIOptions,
		ToolDefinitions: options.ToolDefinitions,
	}, true)
	streamOptions.Messages = buildHistory(allMessages)
	if options.PreHook != nil {
		options.PreHook(utils.ToJson(streamOptions))
	}
	s.logger.Benchmark("Gnani.Stream.llmRequestPrepare", time.Since(start))

	resp := s.completions.NewStreaming(ctx, streamOptions)
	if resp.Err() != nil {
		s.logger.Errorf("Failed to get responses stream: %v", resp.Err())
		return s.handleStreamFailure(requestID, options, metrics, resp.Err(), utils.ToJson(resp), onError)
	}
	defer func() {
		if err := resp.Close(); err != nil {
			s.logger.Warnf("gnani: close stream: %v", err)
		}
	}()

	accumulate, contentBuffer, firstTokenTime, err := s.readStream(resp, requestID, onStream)
	if err != nil {
		return s.handleStreamFailure(requestID, options, metrics, err, nil, onError)
	}
	assistantMsg := completedAssistant(accumulate, contentBuffer)
	protoMsg := &protos.Message{Role: chatRoleAssistant, Message: &protos.Message_Assistant{Assistant: assistantMsg}}
	metrics.OnAddMetrics(completionUsageMetrics(accumulate.Usage)...)
	if firstTokenTime != nil {
		metrics.OnAddMetrics(&protos.Metric{
			Name:        type_enums.TIME_TO_FIRST_TOKEN.String(),
			Value:       fmt.Sprintf("%d", firstTokenTime.Sub(start)),
			Description: "Time to receive first token from LLM",
		})
	}
	metrics.OnSuccess()
	if onMetrics != nil {
		if err := onMetrics(requestID, protoMsg, metrics.Build()); err != nil {
			return s.handleStreamFailure(requestID, options, metrics, err, nil, onError)
		}
	}
	result := utils.ToJson(accumulate)
	if options.PostHook != nil {
		options.PostHook(map[string]interface{}{"result": result}, metrics.Build())
	}
	return nil
}

func (s *caller) readStream(resp *ssestream.Stream[openai.ChatCompletionChunk], requestID string, onStream func(string, *protos.Message) error) (openai.ChatCompletionAccumulator, map[int64]string, *time.Time, error) {
	contents := make(map[int64]string)
	toolChoices := make(map[int64]struct{})
	completion := openai.ChatCompletionAccumulator{}
	var firstToken *time.Time
	for resp.Next() {
		chunk := resp.Current()
		completion.AddChunk(chunk)
		for _, choice := range chunk.Choices {
			if len(choice.Delta.ToolCalls) > 0 {
				toolChoices[choice.Index] = struct{}{}
			}
			content := choice.Delta.Content
			if content == "" {
				continue
			}
			contents[choice.Index] += content
			if _, tool := toolChoices[choice.Index]; tool {
				continue
			}
			if firstToken == nil {
				now := time.Now()
				firstToken = &now
			}
			s.emitToken(requestID, content, onStream)
		}
	}
	return completion, contents, firstToken, streamCompletionError(resp.Err(), completion)
}

func (s *caller) emitToken(requestID, text string, onStream func(string, *protos.Message) error) {
	if onStream == nil {
		return
	}
	message := &protos.Message{Role: chatRoleAssistant, Message: &protos.Message_Assistant{Assistant: &protos.AssistantMessage{Contents: []string{text}}}}
	if err := onStream(requestID, message); err != nil {
		s.logger.Warnf("gnani: error streaming token: %v", err)
	}
}

func streamCompletionError(streamErr error, completion openai.ChatCompletionAccumulator) error {
	if streamErr != nil {
		return streamErr
	}
	if len(completion.Choices) == 0 {
		return fmt.Errorf("gnani: chat stream ended before finish_reason: %w", io.ErrUnexpectedEOF)
	}
	for _, choice := range completion.Choices {
		if choice.FinishReason == "" {
			return fmt.Errorf("gnani: chat stream ended before finish_reason: %w", io.ErrUnexpectedEOF)
		}
	}
	return nil
}

func completedAssistant(completion openai.ChatCompletionAccumulator, contents map[int64]string) *protos.AssistantMessage {
	message := &protos.AssistantMessage{Contents: make([]string, 0), ToolCalls: make([]*protos.ToolCall, 0)}
	for _, choice := range completion.Choices {
		if content := contents[choice.Index]; content != "" {
			message.Contents = append(message.Contents, content)
		}
		for _, tool := range choice.Message.ToolCalls {
			if tool.Type == toolTypeFunction {
				message.ToolCalls = append(message.ToolCalls, &protos.ToolCall{Id: tool.ID, Type: toolTypeFunction, Function: &protos.FunctionCall{Name: tool.Function.Name, Arguments: tool.Function.Arguments}})
			}
		}
	}
	return message
}
