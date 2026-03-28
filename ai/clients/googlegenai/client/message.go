package client

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"bttb/ai/core"

	"google.golang.org/genai"
)

func convertCoreMessagesToGeminiContents(messages []*core.Message) ([]*genai.Content, *genai.Content) {
	if len(messages) == 0 {
		return nil, nil
	}

	toolNameByCallID := map[string]string{}
	toolNameByID := map[string]string{}
	contents := make([]*genai.Content, 0, len(messages))
	systemParts := make([]*genai.Part, 0, 1)
	for _, msg := range messages {
		if msg == nil {
			continue
		}

		if msg.Role == core.SystemMessageRole {
			appendMessageParts(&systemParts, msg)
			continue
		}

		parts := make([]*genai.Part, 0, 1)
		appendMessageParts(&parts, msg)

		for _, tc := range msg.ToolCalls {
			if tc == nil || tc.Name == "" {
				continue
			}
			if tc.CallID != "" {
				toolNameByCallID[tc.CallID] = tc.Name
			}
			if tc.ID != "" {
				toolNameByID[tc.ID] = tc.Name
			}
			if len(tc.ThoughtSignature) == 0 {
				toolText := toolCallText(tc)
				if toolText != "" {
					parts = append(parts, &genai.Part{Text: toolText})
				}
				continue
			}
			var args map[string]any
			if len(tc.Arguments) > 0 {
				if err := json.Unmarshal(tc.Arguments, &args); err != nil {
					args = map[string]any{"_raw": string(tc.Arguments)}
				}
			}
			callID := tc.CallID
			if callID == "" {
				callID = tc.ID
			}
			parts = append(parts, &genai.Part{
				FunctionCall: &genai.FunctionCall{
					ID:   callID,
					Name: tc.Name,
					Args: args,
				},
				ThoughtSignature: tc.ThoughtSignature,
			})
		}

		// Collect tool results into a separate slice — the Gemini API requires
		// FunctionResponse parts in a "user" role content, not in the "model"
		// role content where FunctionCall parts belong.
		toolResultParts := make([]*genai.Part, 0)
		if len(msg.ToolResult) > 0 {
			for _, tr := range msg.ToolResult {
				if tr == nil {
					continue
				}
				payload := toolResultPayload(tr)
				if len(payload) == 0 {
					continue
				}
				if toolName := toolResultName(msg, tr, toolNameByCallID, toolNameByID); toolName != "" {
					toolResultParts = append(toolResultParts, genai.NewPartFromFunctionResponse(toolName, payload))
					continue
				}
				if resultText := toolResultTextFromPayload(payload); resultText != "" {
					toolResultParts = append(toolResultParts, &genai.Part{Text: resultText})
				}
			}
		}

		if len(parts) == 0 && len(toolResultParts) == 0 {
			continue
		}

		if len(parts) > 0 {
			role := genai.RoleUser
			if msg.Role == core.AssistantMessageRole {
				role = genai.RoleModel
			}
			contents = append(contents, &genai.Content{
				Role:  role,
				Parts: parts,
			})
		}

		if len(toolResultParts) > 0 {
			contents = append(contents, &genai.Content{
				Role:  genai.RoleUser,
				Parts: toolResultParts,
			})
		}
	}

	var systemInstruction *genai.Content
	if len(systemParts) > 0 {
		systemInstruction = &genai.Content{
			Role:  genai.RoleUser,
			Parts: systemParts,
		}
	}

	return contents, systemInstruction
}

func toolResultPayload(result *core.ToolResult) map[string]any {
	payload := map[string]any{}
	if result.Output != nil {
		payload["output"] = result.Output
	} else if result.Content != nil {
		payload["output"] = result.Content
	}
	if result.Error != "" {
		payload["error"] = result.Error
	}
	return payload
}

func toolResultTextFromPayload(payload map[string]any) string {
	if len(payload) == 0 {
		return ""
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return string(data)
}

func toolResultName(msg *core.Message, result *core.ToolResult, nameByCallID map[string]string, nameByID map[string]string) string {
	if result == nil {
		return ""
	}
	if msg != nil {
		for _, tc := range msg.ToolCalls {
			if tc == nil || tc.Name == "" {
				continue
			}
			if result.CallID != "" && tc.CallID == result.CallID {
				return tc.Name
			}
			if result.ToolCallID != "" && tc.ID == result.ToolCallID {
				return tc.Name
			}
		}
	}
	if result.CallID != "" && nameByCallID != nil {
		if name := nameByCallID[result.CallID]; name != "" {
			return name
		}
	}
	if result.ToolCallID != "" && nameByID != nil {
		if name := nameByID[result.ToolCallID]; name != "" {
			return name
		}
	}
	return ""
}

func toolCallText(tc *core.ToolCall) string {
	if tc == nil || tc.Name == "" {
		return ""
	}
	argsText := ""
	if len(tc.Arguments) > 0 {
		argsText = string(tc.Arguments)
	}
	if argsText == "" {
		return fmt.Sprintf("Tool call: %s", tc.Name)
	}
	return fmt.Sprintf("Tool call: %s %s", tc.Name, argsText)
}

func appendMessageParts(parts *[]*genai.Part, msg *core.Message) {
	for _, image := range msg.Images {
		if image == nil || image.Base64Encoding == "" {
			continue
		}
		encoded := image.Base64Encoding
		if comma := strings.LastIndex(encoded, ","); comma >= 0 {
			encoded = encoded[comma+1:]
		}
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			continue
		}
		*parts = append(*parts, &genai.Part{
			InlineData: &genai.Blob{
				Data:     data,
				MIMEType: image.MimeType,
			},
		})
	}
	if msg.Content != "" {
		*parts = append(*parts, &genai.Part{Text: msg.Content})
	}
}
