package client

import (
	"encoding/json"
	"strings"

	"bttb/ai/core"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
)

func convertMessageToOpenAIMessage(m *core.Message) openai.ChatCompletionMessageParamUnion {
	switch m.Role {
	case core.UserMessageRole:
		message := openai.UserMessage(m.Content)
		return message
	case core.SystemMessageRole:
		message := openai.SystemMessage(m.Content)
		return message

	case core.AssistantMessageRole:
		message := openai.AssistantMessage(m.Content)

		toolCalls := []openai.ChatCompletionMessageToolCallUnionParam{}
		for _, t := range m.ToolCalls {
			toolCalls = append(toolCalls, openai.ChatCompletionMessageToolCallUnionParam{
				OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
					ID: t.ID,
					Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
						Name:      t.Name,
						Arguments: string(t.Arguments),
					},
				},
			})
		}
		if len(toolCalls) > 0 {
			message.OfAssistant.ToolCalls = toolCalls
		}

		return message

		// case core.ToolMessageRole:
		// 	var s strings.Builder

		// 	s.WriteString(fmt.Sprintf("%v", m.ToolResult[0].Content))

		// 	if m.ToolResult[0].Error != "" {
		// 		s.WriteString(m.ToolResult[0].Error)
		// 	}

		// 	message := openai.ToolMessage(s.String(), m.ToolResult[0].ToolCallID)
		// 	return message
	}

	return openai.ChatCompletionMessageParamUnion{}
}

func convertMessageToOpenAIResponseInputItem(m *core.Message) []responses.ResponseInputItemUnionParam {
	switch m.Role {
	case core.UserMessageRole, core.SystemMessageRole, core.DeveloperMessageRole:

		contentList := []responses.ResponseInputContentUnionParam{}
		if m.Content != "" {
			contentList = append(contentList, responses.ResponseInputContentUnionParam{
				OfInputText: &responses.ResponseInputTextParam{
					Text: m.Content,
					Type: "input_text",
				},
			})
		}

		// TODO: handle images
		// TODO: handle files
		// TODO: handle audio

		if len(contentList) > 0 {
			return []responses.ResponseInputItemUnionParam{
				{
					OfMessage: &responses.EasyInputMessageParam{
						Type: responses.EasyInputMessageTypeMessage,
						Role: responses.EasyInputMessageRole(string(m.Role)),
						Content: responses.EasyInputMessageContentUnionParam{
							OfInputItemContentList: contentList,
						},
					},
				},
			}
		}

		return []responses.ResponseInputItemUnionParam{}

	case core.AssistantMessageRole:
		responseItems := []responses.ResponseInputItemUnionParam{}
		contentList := []responses.ResponseInputContentUnionParam{}

		if m.Content != "" {
			contentList = append(contentList, responses.ResponseInputContentUnionParam{
				OfInputText: &responses.ResponseInputTextParam{
					Text: m.Content,
					Type: "output_text",
				},
			})
		}

		if len(contentList) > 0 {
			responseItems = append(responseItems, responses.ResponseInputItemUnionParam{
				OfMessage: &responses.EasyInputMessageParam{
					Type: responses.EasyInputMessageTypeMessage,
					Role: responses.EasyInputMessageRole(string(m.Role)),
					Content: responses.EasyInputMessageContentUnionParam{
						OfInputItemContentList: contentList,
					},
				},
			})
		}

		// if m.Reasoning != nil {
		// 	responseItems = append(responseItems,
		// 		responses.ResponseInputItemParamOfReasoning(m.ItemID, []responses.ResponseReasoningItemSummaryParam{}),
		// 	)
		// }

		if len(m.ToolCalls) > 0 {
			for _, tc := range m.ToolCalls {
				responseItems = append(responseItems,
					responses.ResponseInputItemParamOfFunctionCall(string(tc.Arguments), tc.CallID, tc.Name),
				)
			}
		}

		if len(m.ToolResult) > 0 {
			for _, tr := range m.ToolResult {
				var outputStr string
				switch v := tr.Output.(type) {
				case string:
					outputStr = v
				default:
					b, err := json.Marshal(v)
					if err == nil {
						outputStr = string(b)
					} else {
						outputStr = ""
					}
				}
				responseItems = append(responseItems,
					responses.ResponseInputItemParamOfFunctionCallOutput(tr.CallID, outputStr),
				)
			}
		}

		return responseItems
	}

	// if len(m.ContentOutput) > 0 {
	// 	responseItems := []responses.ResponseInputItemUnionParam{}
	// 	for _, co := range m.ContentOutput {
	// 		// 'reasoning' gets its own item
	// 		if co.Type == "reasoning" {
	// 			responseItems = append(responseItems,
	// 				responses.ResponseInputItemParamOfReasoning(m.ItemID, []responses.ResponseReasoningItemSummaryParam{}),
	// 			)
	// 			continue
	// 		}
	// 		content := []responses.ResponseOutputMessageContentUnionParam{}
	// 		switch co.Type {
	// 		case "refusal":
	// 			content = append(content, responses.ResponseOutputMessageContentUnionParam{
	// 				OfRefusal: &responses.ResponseOutputRefusalParam{Refusal: co.Refusal}})
	// 		case "output_text":
	// 			content = append(content, responses.ResponseOutputMessageContentUnionParam{
	// 				OfOutputText: &responses.ResponseOutputTextParam{Text: co.Text}})
	// 		}
	// 		// Provide a stable id that matches SDK pattern requirements
	// 		responseItems = append(responseItems,
	// 			responses.ResponseInputItemParamOfOutputMessage(content, m.ItemID, responses.ResponseOutputMessageStatusCompleted),
	// 		)
	// 	}
	// 	return responseItems
	// }

	return []responses.ResponseInputItemUnionParam{}
}

func convertOpenAIMessageToMessage(m *openai.Message) core.Message {
	content := strings.Builder{}

	for _, c := range m.Content {
		_, err := content.WriteString(c.Text.Value)
		if err != nil {
			panic(err)
		}
	}

	switch m.Role {
	case "user":
		return core.Message{
			Role:    core.UserMessageRole,
			Content: content.String(),
		}

	case "assistant":
		return core.Message{
			Role:    core.AssistantMessageRole,
			Content: content.String(),
		}
	}

	return core.Message{}
}

func OpenAIChatCompletionMessageToAgentAPIMessage(m *openai.ChatCompletionMessage) core.Message {
	switch m.Role {
	case "user":
		return core.Message{
			Role:    core.UserMessageRole,
			Content: m.Content,
		}

	case "assistant":
		t := []*core.ToolCall{}

		for _, tool := range m.ToolCalls {
			t = append(t, &core.ToolCall{
				ID:        tool.ID,
				Name:      tool.Function.Name,
				Arguments: json.RawMessage(tool.Function.Arguments),
			})
		}

		return core.Message{
			Role:      core.AssistantMessageRole,
			Content:   m.Content,
			ToolCalls: t,
		}
	}

	return core.Message{}
}
