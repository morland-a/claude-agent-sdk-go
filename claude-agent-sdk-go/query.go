package claudeagentsdk

import (
	"context"
	"encoding/json"
	"fmt"
)

// Query sends a one-shot prompt to Claude and returns a channel of messages.
// The channel is closed when all messages have been received or an error occurs.
//
// Example:
//
//	msgs, errc := claudeagentsdk.Query(ctx, "What is 2+2?", nil)
//	for msg := range msgs {
//	    switch m := msg.(type) {
//	    case claudeagentsdk.AssistantMessage:
//	        // handle assistant message
//	    case claudeagentsdk.ResultMessage:
//	        fmt.Printf("Cost: %v USD\n", m.TotalCostUSD)
//	    }
//	}
//	if err := <-errc; err != nil {
//	    log.Fatal(err)
//	}
func Query(ctx context.Context, prompt string, options *ClaudeAgentOptions) (<-chan Message, <-chan error) {
	msgCh := make(chan Message, 64)
	errCh := make(chan error, 1)

	go func() {
		defer close(msgCh)
		defer close(errCh)

		if options == nil {
			options = &ClaudeAgentOptions{}
		}

		t, err := newTransport(options)
		if err != nil {
			errCh <- err
			return
		}

		if err := t.Connect(ctx); err != nil {
			errCh <- err
			return
		}
		defer t.Close()

		rawMsgCh, rawErrCh := t.ReadMessages(ctx)

		// Send initialize control request (streaming mode)
		initReq := map[string]any{
			"type": "control_request",
			"request_id": "init-1",
			"request": map[string]any{
				"subtype": "initialize",
				"hooks":   nil,
			},
		}
		if options.Agents != nil {
			agents := map[string]map[string]any{}
			for name, def := range options.Agents {
				b, _ := json.Marshal(def)
				var m map[string]any
				_ = json.Unmarshal(b, &m)
				// Remove nil values
				for k, v := range m {
					if v == nil {
						delete(m, k)
					}
				}
				agents[name] = m
			}
			initReq["request"].(map[string]any)["agents"] = agents
		}

		initBytes, _ := json.Marshal(initReq)
		if err := t.Write(ctx, string(initBytes)+"\n"); err != nil {
			errCh <- fmt.Errorf("failed to send initialize request: %w", err)
			return
		}

		// Send the user prompt
		promptMsg := map[string]any{
			"type": "user",
			"message": map[string]any{
				"role":    "user",
				"content": prompt,
			},
		}
		promptBytes, _ := json.Marshal(promptMsg)
		if err := t.Write(ctx, string(promptBytes)+"\n"); err != nil {
			errCh <- fmt.Errorf("failed to send prompt: %w", err)
			return
		}

		// Close stdin after sending prompt (no MCP servers or hooks needing it open)
		if err := t.EndInput(); err != nil {
			// Non-fatal: log and continue
			_ = err
		}

		// Read and parse messages
		initHandled := false
		for {
			select {
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			case rawMsg, ok := <-rawMsgCh:
				if !ok {
					// Channel closed; check for transport error
					select {
					case err := <-rawErrCh:
						if err != nil {
							errCh <- err
						}
					default:
					}
					return
				}

				// Handle control responses (initialize ack)
				if rawMsg["type"] == "control_response" {
					initHandled = true
					continue
				}
				_ = initHandled

				msg, err := ParseMessage(rawMsg)
				if err != nil {
					errCh <- err
					return
				}
				if msg == nil {
					continue
				}

				select {
				case msgCh <- msg:
				case <-ctx.Done():
					return
				}
			case err := <-rawErrCh:
				if err != nil {
					errCh <- err
				}
				return
			}
		}
	}()

	return msgCh, errCh
}

// QueryStream sends a one-shot prompt using a stream of input messages.
// The inputCh channel should yield JSON message maps and be closed when done.
func QueryStream(ctx context.Context, inputCh <-chan map[string]any, options *ClaudeAgentOptions) (<-chan Message, <-chan error) {
	msgCh := make(chan Message, 64)
	errCh := make(chan error, 1)

	go func() {
		defer close(msgCh)
		defer close(errCh)

		if options == nil {
			options = &ClaudeAgentOptions{}
		}

		t, err := newTransport(options)
		if err != nil {
			errCh <- err
			return
		}

		if err := t.Connect(ctx); err != nil {
			errCh <- err
			return
		}
		defer t.Close()

		rawMsgCh, rawErrCh := t.ReadMessages(ctx)

		// Stream input messages in background
		go func() {
			for msg := range inputCh {
				b, _ := json.Marshal(msg)
				if err := t.Write(ctx, string(b)+"\n"); err != nil {
					return
				}
			}
			_ = t.EndInput()
		}()

		for {
			select {
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			case rawMsg, ok := <-rawMsgCh:
				if !ok {
					select {
					case err := <-rawErrCh:
						if err != nil {
							errCh <- err
						}
					default:
					}
					return
				}
				if rawMsg["type"] == "control_response" {
					continue
				}
				msg, err := ParseMessage(rawMsg)
				if err != nil {
					errCh <- err
					return
				}
				if msg == nil {
					continue
				}
				select {
				case msgCh <- msg:
				case <-ctx.Done():
					return
				}
			case err := <-rawErrCh:
				if err != nil {
					errCh <- err
				}
				return
			}
		}
	}()

	return msgCh, errCh
}

