// Rapida – Open Source Voice AI Orchestration Platform
// Copyright (C) 2023-2025 Prashant Srivastav <prashant@rapida.ai>
// Licensed under a modified GPL-2.0. See the LICENSE file for details.

package gnani

import (
	"encoding/json"
	"fmt"
	"strings"

	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/shared"

	internal_callers "github.com/rapidaai/api/integration-api/internal/type"
	"github.com/rapidaai/pkg/commons"
	type_enums "github.com/rapidaai/pkg/types/enums"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
)

const modelNameOption = "model.name"

func buildHistory(allMessages []*protos.Message) []openai.ChatCompletionMessageParamUnion {
	messages := make([]openai.ChatCompletionMessageParamUnion, 0, len(allMessages))
	for _, message := range allMessages {
		switch message.GetRole() {
		case chatRoleUser:
			if user := message.GetUser(); user != nil {
				messages = append(messages, openai.UserMessage(user.GetContent()))
			}
		case chatRoleAssistant:
			if assistant := message.GetAssistant(); assistant != nil {
				if content, ok := assistantHistory(assistant); ok {
					messages = append(messages, content)
				}
			}
		case "system":
			if system := message.GetSystem(); system != nil && system.GetContent() != "" {
				messages = append(messages, openai.SystemMessage(system.GetContent()))
			}
		case "tool":
			messages = appendToolHistory(messages, message.GetTool())
		}
	}
	return messages
}

func appendToolHistory(messages []openai.ChatCompletionMessageParamUnion, tool *protos.ToolMessage) []openai.ChatCompletionMessageParamUnion {
	if tool == nil {
		return messages
	}
	for _, result := range tool.GetTools() {
		messages = append(messages, openai.ToolMessage(result.GetContent(), result.GetId()))
	}
	return messages
}

func assistantHistory(assistant *protos.AssistantMessage) (openai.ChatCompletionMessageParamUnion, bool) {
	content := strings.Join(assistant.GetContents(), "")
	result := openai.ChatCompletionAssistantMessageParam{}
	if content != "" {
		result.Content = openai.ChatCompletionAssistantMessageParamContentUnion{OfString: openai.String(content)}
	}
	for _, call := range assistant.GetToolCalls() {
		if call.GetFunction() == nil {
			continue
		}
		result.ToolCalls = append(result.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{
			OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
				ID: call.GetId(),
				Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
					Name:      call.GetFunction().GetName(),
					Arguments: call.GetFunction().GetArguments(),
				},
			},
		})
	}
	return openai.ChatCompletionMessageParamUnion{OfAssistant: &result}, content != "" || len(result.ToolCalls) > 0
}

func newChatCompletionParams(
	logger commons.Logger,
	opts *internal_callers.ChatCompletionOptions,
	streaming bool,
) openai.ChatCompletionNewParams {
	options := openai.ChatCompletionNewParams{}
	if streaming {
		options.StreamOptions = openai.ChatCompletionStreamOptionsParam{
			IncludeUsage: openai.Bool(true),
		}
	}

	options.Tools = buildTools(opts.ToolDefinitions)
	directParams, modelParams := modelParameters(opts, &options)

	extraFields := map[string]interface{}{}
	applyChatCompletionParameters(logger, &options, opts, directParams, extraFields)
	applyChatCompletionParameters(logger, &options, opts, modelParams, extraFields)
	if len(extraFields) > 0 {
		options.SetExtraFields(extraFields)
	}

	prepareRequest(&options)
	return options
}

func buildTools(definitions []*internal_callers.ToolDefinition) []openai.ChatCompletionToolUnionParam {
	if len(definitions) == 0 {
		return nil
	}
	tools := make([]openai.ChatCompletionToolUnionParam, 0, len(definitions))
	for _, definition := range definitions {
		if definition.Type != toolTypeFunction || definition.Function == nil {
			continue
		}
		function := shared.FunctionDefinitionParam{Name: definition.Function.Name}
		if definition.Function.Description != "" {
			function.Description = openai.String(definition.Function.Description)
		}
		if definition.Function.Parameters != nil {
			function.Parameters = definition.Function.Parameters.ToMap()
		} else {
			function.Parameters = map[string]interface{}{"type": "object", "properties": map[string]interface{}{}}
		}
		tools = append(tools, openai.ChatCompletionFunctionTool(function))
	}
	return tools
}

func modelParameters(opts *internal_callers.ChatCompletionOptions, options *openai.ChatCompletionNewParams) (map[string]interface{}, map[string]interface{}) {
	direct, nested := make(map[string]interface{}), make(map[string]interface{})
	for key, value := range opts.ModelParameter {
		if value == nil {
			continue
		}
		switch key {
		case modelNameOption:
			if name, err := utils.AnyToString(value); err == nil {
				options.Model = name
			}
		case "model.id":
			// Catalog identifiers are not provider model names.
		case "model.parameters":
			if values, err := utils.AnyToJSON(value); err == nil {
				nested = values
			}
		default:
			if !strings.HasPrefix(key, "model.") {
				continue
			}
			if raw, err := utils.AnyToInterface(value); err == nil {
				direct[strings.TrimPrefix(key, "model.")] = raw
			}
		}
	}
	return direct, nested
}

func applyChatCompletionParameters(logger commons.Logger, options *openai.ChatCompletionNewParams, opts *internal_callers.ChatCompletionOptions, params map[string]interface{}, extraFields map[string]interface{}) {
	for key, value := range params {
		if applySamplingParameter(options, strings.ToLower(key), value) {
			continue
		}
		switch strings.ToLower(key) {
		case chatRoleUser, "reasoning_effort", "seed", "top_logprobs", "metadata":
			applyRequestParameter(options, strings.ToLower(key), value)
		case "tool_choice":
			applyToolChoice(logger, options, opts, value)
		case "response_format":
			applyResponseFormat(options, value)
		default:
			extraFields[key] = value
		}
	}
}

func applySamplingParameter(options *openai.ChatCompletionNewParams, key string, value interface{}) bool {
	switch key {
	case "frequency_penalty":
		if v, ok := toFloat64(value); ok {
			options.FrequencyPenalty = openai.Float(v)
		}
	case "temperature":
		if v, ok := toFloat64(value); ok {
			options.Temperature = openai.Float(v)
		}
	case "top_p":
		if v, ok := toFloat64(value); ok {
			options.TopP = openai.Float(v)
		}
	case "presence_penalty":
		if v, ok := toFloat64(value); ok {
			options.PresencePenalty = openai.Float(v)
		}
	case "max_tokens":
		if v, ok := toInt64(value); ok {
			options.MaxTokens = openai.Int(v)
		}
	case "max_completion_tokens":
		if v, ok := toInt64(value); ok {
			options.MaxCompletionTokens = openai.Int(v)
		}
	case "stop":
		options.Stop.OfStringArray = append(options.Stop.OfStringArray, toStringSlice(value)...)
	default:
		return false
	}
	return true
}

func applyRequestParameter(options *openai.ChatCompletionNewParams, key string, value interface{}) {
	switch key {
	case chatRoleUser:
		if v, ok := toString(value); ok {
			options.User = openai.String(v)
		}
	case "reasoning_effort":
		if v, ok := toString(value); ok {
			options.ReasoningEffort = shared.ReasoningEffort(v)
		}
	case "seed":
		if v, ok := toInt64(value); ok {
			options.Seed = openai.Int(v)
		}
	case "top_logprobs":
		if v, ok := toInt64(value); ok {
			options.TopLogprobs = openai.Int(v)
		}
	case "metadata":
		if v, ok := toStringMap(value); ok {
			options.Metadata = shared.Metadata(v)
		}
	}
}

func applyToolChoice(logger commons.Logger, options *openai.ChatCompletionNewParams, opts *internal_callers.ChatCompletionOptions, value interface{}) {
	if len(opts.ToolDefinitions) == 0 {
		return
	}
	choice, ok := toString(value)
	if !ok {
		return
	}
	switch choice {
	case "auto", "required", optionNone:
		options.ToolChoice = openai.ChatCompletionToolChoiceOptionUnionParam{OfAuto: openai.String(choice)}
	default:
		logger.Warnf("gnani: unknown tool_choice %q", choice)
	}
}

func applyResponseFormat(options *openai.ChatCompletionNewParams, value interface{}) {
	format, ok := toMap(value)
	if !ok {
		return
	}
	kind, ok := format["type"].(string)
	if !ok {
		return
	}
	switch kind {
	case "json_object":
		options.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{OfJSONObject: &openai.ResponseFormatJSONObjectParam{}}
	case "text":
		options.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{OfText: &shared.ResponseFormatTextParam{}}
	case "json_schema":
		schema, ok := format["json_schema"].(map[string]interface{})
		if !ok {
			return
		}
		var parsed shared.ResponseFormatJSONSchemaJSONSchemaParam
		data, err := json.Marshal(schema)
		if err != nil {
			return
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			return
		}
		options.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{JSONSchema: parsed}}
	}
}

func completionUsageMetrics(usages openai.CompletionUsage) []*protos.Metric {
	return []*protos.Metric{
		{
			Name:        type_enums.OUTPUT_TOKEN.String(),
			Value:       fmt.Sprintf("%d", usages.CompletionTokens),
			Description: "LLM Output token",
		},
		{
			Name:        type_enums.INPUT_TOKEN.String(),
			Value:       fmt.Sprintf("%d", usages.PromptTokens),
			Description: "LLM Input token",
		},
		{
			Name:        type_enums.TOTAL_TOKEN.String(),
			Value:       fmt.Sprintf("%d", usages.TotalTokens),
			Description: "LLM Total token",
		},
	}
}

func toString(value interface{}) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case fmt.Stringer:
		return v.String(), true
	case float64:
		return fmt.Sprintf("%v", v), true
	case int:
		return fmt.Sprintf("%d", v), true
	case int64:
		return fmt.Sprintf("%d", v), true
	case bool:
		if v {
			return "true", true
		}
		return "false", true
	default:
		return "", false
	}
}

func toInt64(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case float64:
		return int64(v), true
	case float32:
		return int64(v), true
	case json.Number:
		i, err := v.Int64()
		return i, err == nil
	case string:
		n := json.Number(v)
		i, err := n.Int64()
		return i, err == nil
	default:
		return 0, false
	}
}

func toFloat64(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		n := json.Number(v)
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func toStringSlice(value interface{}) []string {
	switch v := value.(type) {
	case string:
		parts := strings.Split(v, ",")
		out := make([]string, 0, len(parts))
		for _, item := range parts {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			out = append(out, item)
		}
		return out
	case []string:
		return v
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if str, ok := toString(item); ok && str != "" {
				out = append(out, str)
			}
		}
		return out
	default:
		return nil
	}
}

func toMap(value interface{}) (map[string]interface{}, bool) {
	switch v := value.(type) {
	case map[string]interface{}:
		return v, true
	case string:
		rst := map[string]interface{}{}
		if err := json.Unmarshal([]byte(v), &rst); err != nil {
			return nil, false
		}
		return rst, true
	default:
		return nil, false
	}
}

func toStringMap(value interface{}) (map[string]string, bool) {
	switch v := value.(type) {
	case map[string]string:
		return v, true
	case map[string]interface{}:
		out := make(map[string]string, len(v))
		for key, item := range v {
			strValue, ok := toString(item)
			if !ok {
				continue
			}
			out[key] = strValue
		}
		return out, true
	case string:
		asMap := map[string]interface{}{}
		if err := json.Unmarshal([]byte(v), &asMap); err != nil {
			return nil, false
		}
		return toStringMap(asMap)
	default:
		return nil, false
	}
}
