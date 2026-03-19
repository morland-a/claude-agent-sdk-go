package claude

import (
	"encoding/json"
	"fmt"
)

// ParseMessage converts a raw map (from CLI JSON output) into a typed Message.
// It returns nil (without error) for unrecognized message types so that newer
// CLI versions do not crash older SDK versions.
func ParseMessage(data map[string]any) (Message, error) {
	if data == nil {
		return nil, NewMessageParseError("nil message data", nil)
	}

	msgType, _ := data["type"].(string)
	if msgType == "" {
		return nil, NewMessageParseError("message missing 'type' field", data)
	}

	switch msgType {
	case "user":
		return parseUserMessage(data)
	case "assistant":
		return parseAssistantMessage(data)
	case "system":
		return parseSystemMessage(data)
	case "result":
		return parseResultMessage(data)
	case "stream_event":
		return parseStreamEvent(data)
	case "rate_limit_event":
		return parseRateLimitEvent(data)
	default:
		// Forward-compatible: skip unrecognised message types.
		return nil, nil
	}
}

// ParseMessageFromJSON is a convenience that unmarshals a json.RawMessage
// and then calls ParseMessage.
func ParseMessageFromJSON(raw json.RawMessage) (Message, error) {
	if len(raw) == 0 {
		return nil, NewMessageParseError("empty message data", nil)
	}

	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, NewMessageParseError(fmt.Sprintf("invalid JSON: %v", err), nil)
	}

	return ParseMessage(data)
}

// ---------------------------------------------------------------------------
// Internal parsers
// ---------------------------------------------------------------------------

func parseUserMessage(data map[string]any) (*UserMessage, error) {
	msg := &UserMessage{}
	if v, ok := data["uuid"].(string); ok {
		msg.UUID = &v
	}
	if v, ok := data["parent_tool_use_id"].(string); ok {
		msg.ParentToolUseID = &v
	}

	if tur, ok := data["tool_use_result"].(map[string]any); ok {
		msg.ToolUseResult = tur
	}

	message, ok := data["message"].(map[string]any)
	if !ok {
		return nil, NewMessageParseError("missing 'message' field in user message", data)
	}

	content := message["content"]

	switch c := content.(type) {
	case string:
		msg.Content = []ContentBlock{&TextBlock{Text: c}}
	case []any:
		blocks, err := parseContentBlocksFromSlice(c)
		if err != nil {
			msg.Content = nil
		} else {
			msg.Content = blocks
		}
	default:
		msg.Content = nil
	}

	return msg, nil
}

func parseAssistantMessage(data map[string]any) (*AssistantMessage, error) {
	msg := &AssistantMessage{}
	if v, ok := data["parent_tool_use_id"].(string); ok {
		msg.ParentToolUseID = &v
	}
	if v, ok := data["error"].(string); ok {
		msg.Error = &v
	}

	message, ok := data["message"].(map[string]any)
	if !ok {
		return nil, NewMessageParseError("missing 'message' field in assistant message", data)
	}

	msg.Model, _ = message["model"].(string)
	if usage, ok := message["usage"].(map[string]any); ok {
		msg.Usage = usage
	}

	contentRaw, ok := message["content"].([]any)
	if !ok {
		msg.Content = []ContentBlock{}
		return msg, nil
	}

	blocks, err := parseContentBlocksFromSlice(contentRaw)
	if err != nil {
		return nil, NewMessageParseError(
			fmt.Sprintf("failed to parse assistant content blocks: %v", err), data)
	}
	msg.Content = blocks

	return msg, nil
}

func parseSystemMessage(data map[string]any) (Message, error) {
	subtype, _ := data["subtype"].(string)
	if subtype == "" {
		return nil, NewMessageParseError("system message missing 'subtype' field", data)
	}

	base := SystemMessage{
		Subtype: subtype,
		Data:    data,
	}

	switch subtype {
	case "task_started":
		msg := &TaskStartedMessage{SystemMessage: base}
		msg.TaskID, _ = data["task_id"].(string)
		msg.Description, _ = data["description"].(string)
		msg.UUID, _ = data["uuid"].(string)
		msg.SessionID, _ = data["session_id"].(string)
		msg.ToolUseID, _ = data["tool_use_id"].(string)
		msg.TaskType, _ = data["task_type"].(string)
		return msg, nil

	case "task_progress":
		msg := &TaskProgressMessage{SystemMessage: base}
		msg.TaskID, _ = data["task_id"].(string)
		msg.Description, _ = data["description"].(string)
		msg.UUID, _ = data["uuid"].(string)
		msg.SessionID, _ = data["session_id"].(string)
		msg.ToolUseID, _ = data["tool_use_id"].(string)
		msg.LastToolName, _ = data["last_tool_name"].(string)
		if usageMap, ok := data["usage"].(map[string]any); ok {
			msg.Usage = TaskUsage{
				TotalTokens: intFromFloat(usageMap["total_tokens"]),
				ToolUses:    intFromFloat(usageMap["tool_uses"]),
				DurationMS:  intFromFloat(usageMap["duration_ms"]),
			}
		}
		return msg, nil

	case "task_notification":
		msg := &TaskNotificationMessage{SystemMessage: base}
		msg.TaskID, _ = data["task_id"].(string)
		msg.Status, _ = data["status"].(string)
		msg.OutputFile, _ = data["output_file"].(string)
		msg.Summary, _ = data["summary"].(string)
		msg.UUID, _ = data["uuid"].(string)
		msg.SessionID, _ = data["session_id"].(string)
		msg.ToolUseID, _ = data["tool_use_id"].(string)
		if usageMap, ok := data["usage"].(map[string]any); ok {
			usage := TaskUsage{
				TotalTokens: intFromFloat(usageMap["total_tokens"]),
				ToolUses:    intFromFloat(usageMap["tool_uses"]),
				DurationMS:  intFromFloat(usageMap["duration_ms"]),
			}
			msg.Usage = &usage
		}
		return msg, nil

	default:
		return &base, nil
	}
}

func parseResultMessage(data map[string]any) (*ResultMessage, error) {
	msg := &ResultMessage{}
	msg.Subtype, _ = data["subtype"].(string)
	msg.SessionID, _ = data["session_id"].(string)
	if v, ok := data["stop_reason"].(string); ok {
		msg.StopReason = &v
	}
	if v, ok := data["result"].(string); ok {
		msg.Result = &v
	}
	msg.IsError, _ = data["is_error"].(bool)
	msg.StructuredOutput = data["structured_output"]

	if v, ok := data["duration_ms"].(float64); ok {
		msg.DurationMS = int(v)
	}

	if v, ok := data["duration_api_ms"].(float64); ok {
		msg.DurationAPIMS = int(v)
	}

	if v, ok := data["num_turns"].(float64); ok {
		msg.NumTurns = int(v)
	}

	if v, ok := data["total_cost_usd"].(float64); ok {
		msg.TotalCostUSD = &v
	}

	if usage, ok := data["usage"].(map[string]any); ok {
		msg.Usage = usage
	}

	return msg, nil
}

func parseStreamEvent(data map[string]any) (*StreamEvent, error) {
	msg := &StreamEvent{}
	msg.UUID, _ = data["uuid"].(string)
	msg.SessionID, _ = data["session_id"].(string)
	if v, ok := data["parent_tool_use_id"].(string); ok {
		msg.ParentToolUseID = &v
	}

	if event, ok := data["event"].(map[string]any); ok {
		msg.Event = event
	}

	return msg, nil
}

func parseRateLimitEvent(data map[string]any) (*RateLimitEvent, error) {
	msg := &RateLimitEvent{}
	msg.UUID, _ = data["uuid"].(string)
	msg.SessionID, _ = data["session_id"].(string)

	info, ok := data["rate_limit_info"].(map[string]any)
	if !ok {
		return nil, NewMessageParseError("missing 'rate_limit_info' in rate_limit_event", data)
	}

	msg.RateLimitInfo = RateLimitInfo{
		Status: getString(info, "status"),
		Raw:    info,
	}

	if v, ok := info["resetsAt"].(float64); ok {
		val := int64(v)
		msg.RateLimitInfo.ResetsAt = &val
	}
	if v, ok := info["rateLimitType"].(string); ok {
		msg.RateLimitInfo.RateLimitType = &v
	}
	if v, ok := info["utilization"].(float64); ok {
		msg.RateLimitInfo.Utilization = &v
	}
	if v, ok := info["overageStatus"].(string); ok {
		msg.RateLimitInfo.OverageStatus = &v
	}
	if v, ok := info["overageResetsAt"].(float64); ok {
		val := int64(v)
		msg.RateLimitInfo.OverageResetsAt = &val
	}
	if v, ok := info["overageDisabledReason"].(string); ok {
		msg.RateLimitInfo.OverageDisabledReason = &v
	}

	return msg, nil
}

// ---------------------------------------------------------------------------
// Content block parsing
// ---------------------------------------------------------------------------

func parseContentBlocksFromSlice(raw []any) ([]ContentBlock, error) {
	result := make([]ContentBlock, 0, len(raw))
	for _, item := range raw {
		blockMap, ok := item.(map[string]any)
		if !ok {
			continue
		}

		blockType, _ := blockMap["type"].(string)
		switch blockType {
		case "text":
			text, _ := blockMap["text"].(string)
			result = append(result, &TextBlock{Text: text})

		case "thinking":
			thinking, _ := blockMap["thinking"].(string)
			sig, _ := blockMap["signature"].(string)
			result = append(result, &ThinkingBlock{Thinking: thinking, Signature: sig})

		case "tool_use":
			id, _ := blockMap["id"].(string)
			name, _ := blockMap["name"].(string)
			inputRaw := blockMap["input"]
			inputBytes, err := json.Marshal(inputRaw)
			if err != nil {
				inputBytes = []byte("{}")
			}
			result = append(result, &ToolUseBlock{ID: id, Name: name, Input: json.RawMessage(inputBytes)})

		case "tool_result":
			toolUseID, _ := blockMap["tool_use_id"].(string)
			content := blockMap["content"]
			var contentJSON json.RawMessage
			if content != nil {
				b, err := json.Marshal(content)
				if err == nil {
					contentJSON = json.RawMessage(b)
				}
			}
			var isError *bool
			if v, ok := blockMap["is_error"].(bool); ok {
				isError = &v
			}
			result = append(result, &ToolResultBlock{ToolUseID: toolUseID, Content: contentJSON, IsError: isError})

		// Skip unknown block types for forward compatibility.
		}
	}
	return result, nil
}

// getString safely extracts a string from a map.
func getString(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// intFromFloat converts a float64 (from JSON) to int.
func intFromFloat(v any) int {
	if f, ok := v.(float64); ok {
		return int(f)
	}
	return 0
}
