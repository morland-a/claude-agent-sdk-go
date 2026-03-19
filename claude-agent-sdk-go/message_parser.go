package claudeagentsdk

import (
	"fmt"
	"log"
)

// ParseMessage parses a raw CLI JSON message into a typed Message.
// Returns nil for unknown message types (forward-compatible).
func ParseMessage(data map[string]any) (Message, error) {
	if data == nil {
		return nil, NewMessageParseError("invalid message data: nil", nil)
	}

	msgType, ok := data["type"].(string)
	if !ok || msgType == "" {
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
		log.Printf("Skipping unknown message type: %s", msgType)
		return nil, nil
	}
}

func parseUserMessage(data map[string]any) (Message, error) {
	msg, ok := data["message"].(map[string]any)
	if !ok {
		return nil, NewMessageParseError("missing 'message' field in user message", data)
	}

	parentToolUseID, _ := data["parent_tool_use_id"].(string)
	toolUseResult, _ := data["tool_use_result"].(map[string]any)
	uuid, _ := data["uuid"].(string)

	content := msg["content"]
	switch c := content.(type) {
	case string:
		return UserMessage{
			Content:         c,
			UUID:            uuid,
			ParentToolUseID: parentToolUseID,
			ToolUseResult:   toolUseResult,
		}, nil
	case []any:
		blocks, err := parseContentBlocks(c)
		if err != nil {
			return nil, NewMessageParseError(fmt.Sprintf("failed to parse user content blocks: %v", err), data)
		}
		return UserMessage{
			Content:         blocks,
			UUID:            uuid,
			ParentToolUseID: parentToolUseID,
			ToolUseResult:   toolUseResult,
		}, nil
	default:
		return nil, NewMessageParseError("unexpected content type in user message", data)
	}
}

func parseAssistantMessage(data map[string]any) (Message, error) {
	msg, ok := data["message"].(map[string]any)
	if !ok {
		return nil, NewMessageParseError("missing 'message' field in assistant message", data)
	}

	model, _ := msg["model"].(string)
	parentToolUseID, _ := data["parent_tool_use_id"].(string)
	errField, _ := data["error"].(string)
	usage, _ := msg["usage"].(map[string]any)

	rawContent, ok := msg["content"].([]any)
	if !ok {
		return nil, NewMessageParseError("missing or invalid 'content' in assistant message", data)
	}

	blocks, err := parseContentBlocks(rawContent)
	if err != nil {
		return nil, NewMessageParseError(fmt.Sprintf("failed to parse assistant content blocks: %v", err), data)
	}

	return AssistantMessage{
		Content:         blocks,
		Model:           model,
		ParentToolUseID: parentToolUseID,
		Error:           errField,
		Usage:           usage,
	}, nil
}

func parseSystemMessage(data map[string]any) (Message, error) {
	subtype, ok := data["subtype"].(string)
	if !ok {
		return nil, NewMessageParseError("missing 'subtype' field in system message", data)
	}

	base := SystemMessage{
		Subtype: subtype,
		Data:    data,
	}

	switch subtype {
	case "task_started":
		taskID, _ := data["task_id"].(string)
		description, _ := data["description"].(string)
		uuid, _ := data["uuid"].(string)
		sessionID, _ := data["session_id"].(string)
		toolUseID, _ := data["tool_use_id"].(string)
		taskType, _ := data["task_type"].(string)
		if taskID == "" || description == "" || uuid == "" || sessionID == "" {
			return nil, NewMessageParseError("missing required fields in task_started message", data)
		}
		return &TaskStartedMessage{
			SystemMessage: base,
			TaskID:        taskID,
			Description:   description,
			UUID:          uuid,
			SessionID:     sessionID,
			ToolUseID:     toolUseID,
			TaskType:      taskType,
		}, nil

	case "task_progress":
		taskID, _ := data["task_id"].(string)
		description, _ := data["description"].(string)
		uuid, _ := data["uuid"].(string)
		sessionID, _ := data["session_id"].(string)
		toolUseID, _ := data["tool_use_id"].(string)
		lastToolName, _ := data["last_tool_name"].(string)
		usage, err := parseTaskUsage(data["usage"])
		if err != nil {
			return nil, NewMessageParseError(fmt.Sprintf("invalid usage in task_progress: %v", err), data)
		}
		if taskID == "" || description == "" || uuid == "" || sessionID == "" {
			return nil, NewMessageParseError("missing required fields in task_progress message", data)
		}
		return &TaskProgressMessage{
			SystemMessage: base,
			TaskID:        taskID,
			Description:   description,
			Usage:         usage,
			UUID:          uuid,
			SessionID:     sessionID,
			ToolUseID:     toolUseID,
			LastToolName:  lastToolName,
		}, nil

	case "task_notification":
		taskID, _ := data["task_id"].(string)
		status, _ := data["status"].(string)
		outputFile, _ := data["output_file"].(string)
		summary, _ := data["summary"].(string)
		uuid, _ := data["uuid"].(string)
		sessionID, _ := data["session_id"].(string)
		toolUseID, _ := data["tool_use_id"].(string)
		if taskID == "" || status == "" || uuid == "" || sessionID == "" {
			return nil, NewMessageParseError("missing required fields in task_notification message", data)
		}
		var usagePtr *TaskUsage
		if data["usage"] != nil {
			u, err := parseTaskUsage(data["usage"])
			if err == nil {
				usagePtr = &u
			}
		}
		return &TaskNotificationMessage{
			SystemMessage: base,
			TaskID:        taskID,
			Status:        status,
			OutputFile:    outputFile,
			Summary:       summary,
			UUID:          uuid,
			SessionID:     sessionID,
			ToolUseID:     toolUseID,
			Usage:         usagePtr,
		}, nil

	default:
		return base, nil
	}
}

func parseResultMessage(data map[string]any) (Message, error) {
	subtype, _ := data["subtype"].(string)
	sessionID, _ := data["session_id"].(string)

	durationMs, err := toInt(data["duration_ms"])
	if err != nil {
		return nil, NewMessageParseError("missing or invalid 'duration_ms' in result message", data)
	}
	durationAPIMs, err := toInt(data["duration_api_ms"])
	if err != nil {
		return nil, NewMessageParseError("missing or invalid 'duration_api_ms' in result message", data)
	}
	isError, _ := data["is_error"].(bool)
	numTurns, _ := toInt(data["num_turns"])
	stopReason, _ := data["stop_reason"].(string)
	result, _ := data["result"].(string)

	var totalCostUSD *float64
	if v := data["total_cost_usd"]; v != nil {
		if f, ok := toFloat64(v); ok {
			totalCostUSD = &f
		}
	}

	usage, _ := data["usage"].(map[string]any)
	structuredOutput := data["structured_output"]

	return ResultMessage{
		Subtype:          subtype,
		DurationMs:       durationMs,
		DurationAPIMs:    durationAPIMs,
		IsError:          isError,
		NumTurns:         numTurns,
		SessionID:        sessionID,
		StopReason:       stopReason,
		TotalCostUSD:     totalCostUSD,
		Usage:            usage,
		Result:           result,
		StructuredOutput: structuredOutput,
	}, nil
}

func parseStreamEvent(data map[string]any) (Message, error) {
	uuid, _ := data["uuid"].(string)
	sessionID, _ := data["session_id"].(string)
	event, _ := data["event"].(map[string]any)
	parentToolUseID, _ := data["parent_tool_use_id"].(string)
	if uuid == "" || sessionID == "" {
		return nil, NewMessageParseError("missing required fields in stream_event", data)
	}
	return StreamEvent{
		UUID:            uuid,
		SessionID:       sessionID,
		Event:           event,
		ParentToolUseID: parentToolUseID,
	}, nil
}

func parseRateLimitEvent(data map[string]any) (Message, error) {
	uuid, _ := data["uuid"].(string)
	sessionID, _ := data["session_id"].(string)
	infoRaw, ok := data["rate_limit_info"].(map[string]any)
	if !ok {
		return nil, NewMessageParseError("missing 'rate_limit_info' in rate_limit_event", data)
	}

	status, _ := infoRaw["status"].(string)
	rateLimitType, _ := infoRaw["rateLimitType"].(string)
	overageStatus, _ := infoRaw["overageStatus"].(string)
	overageDisabledReason, _ := infoRaw["overageDisabledReason"].(string)

	var resetsAt *int64
	if v := infoRaw["resetsAt"]; v != nil {
		if i, err := toInt64(v); err == nil {
			resetsAt = &i
		}
	}
	var overageResetsAt *int64
	if v := infoRaw["overageResetsAt"]; v != nil {
		if i, err := toInt64(v); err == nil {
			overageResetsAt = &i
		}
	}
	var utilization *float64
	if v := infoRaw["utilization"]; v != nil {
		if f, ok := toFloat64(v); ok {
			utilization = &f
		}
	}

	return RateLimitEvent{
		RateLimitInfo: RateLimitInfo{
			Status:               status,
			ResetsAt:             resetsAt,
			RateLimitType:        rateLimitType,
			Utilization:          utilization,
			OverageStatus:        overageStatus,
			OverageResetsAt:      overageResetsAt,
			OverageDisabledReason: overageDisabledReason,
			Raw:                  infoRaw,
		},
		UUID:      uuid,
		SessionID: sessionID,
	}, nil
}

func parseContentBlocks(raw []any) ([]ContentBlock, error) {
	var blocks []ContentBlock
	for _, item := range raw {
		block, ok := item.(map[string]any)
		if !ok {
			continue
		}
		blockType, _ := block["type"].(string)
		switch blockType {
		case "text":
			text, _ := block["text"].(string)
			blocks = append(blocks, TextBlock{Text: text})
		case "thinking":
			thinking, _ := block["thinking"].(string)
			signature, _ := block["signature"].(string)
			blocks = append(blocks, ThinkingBlock{Thinking: thinking, Signature: signature})
		case "tool_use":
			id, _ := block["id"].(string)
			name, _ := block["name"].(string)
			input, _ := block["input"].(map[string]any)
			blocks = append(blocks, ToolUseBlock{ID: id, Name: name, Input: input})
		case "tool_result":
			toolUseID, _ := block["tool_use_id"].(string)
			isErrRaw, hasIsErr := block["is_error"]
			var isErrPtr *bool
			if hasIsErr && isErrRaw != nil {
				if b, ok := isErrRaw.(bool); ok {
					isErrPtr = &b
				}
			}
			blocks = append(blocks, ToolResultBlock{
				ToolUseID: toolUseID,
				Content:   block["content"],
				IsError:   isErrPtr,
			})
		}
	}
	return blocks, nil
}

func parseTaskUsage(raw any) (TaskUsage, error) {
	m, ok := raw.(map[string]any)
	if !ok {
		return TaskUsage{}, fmt.Errorf("usage is not an object")
	}
	totalTokens, _ := toInt(m["total_tokens"])
	toolUses, _ := toInt(m["tool_uses"])
	durationMs, _ := toInt(m["duration_ms"])
	return TaskUsage{
		TotalTokens: totalTokens,
		ToolUses:    toolUses,
		DurationMs:  durationMs,
	}, nil
}

// toInt converts JSON number (float64) or string to int.
func toInt(v any) (int, error) {
	switch n := v.(type) {
	case float64:
		return int(n), nil
	case int:
		return n, nil
	case int64:
		return int(n), nil
	case nil:
		return 0, fmt.Errorf("nil value")
	default:
		return 0, fmt.Errorf("cannot convert %T to int", v)
	}
}

func toInt64(v any) (int64, error) {
	switch n := v.(type) {
	case float64:
		return int64(n), nil
	case int64:
		return n, nil
	case int:
		return int64(n), nil
	default:
		return 0, fmt.Errorf("cannot convert %T to int64", v)
	}
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
