package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type ChatAgent struct {
	client       *ChatClient
	tools        []Tool
	messages     []Message
	systemPrompt string
}

func NewChatAgent(client *ChatClient, systemPrompt string) *ChatAgent {
	messages := []Message{}
	if systemPrompt != "" {
		messages = append(messages, Message{Role: "system", Content: systemPrompt})
	}

	return &ChatAgent{
		client:       client,
		tools:        []Tool{},
		messages:     messages,
		systemPrompt: systemPrompt,
	}
}

func (a *ChatAgent) RegisterTool(tool Tool) {
	a.tools = append(a.tools, tool)
}

func (a *ChatAgent) GetHistory() []Message {
	history := make([]Message, len(a.messages))
	copy(history, a.messages)
	return history
}

func (a *ChatAgent) Send(userMessage string, maxIterations int) (string, error) {
	a.messages = append(a.messages, Message{Role: "user", Content: userMessage})

	for i := 0; i < maxIterations; i++ {
		req := ChatRequest{
			Model:       MODEL_NAME,
			Messages:    a.messages,
			Tools:       a.tools,
			ToolChoice:  "auto",
			Temperature: TEMPERATURE,
			MaxTokens:   MAX_TOKENS,
		}

		Log.Request(i+1, req)

		// send the conversation history and tools info to the API
		// get the response which may contain assistant message and tool calls
		resp, err := a.sendRequest(req)
		if err != nil {
			Log.Error("%s", err.Error())
			return "", err
		}

		if len(resp.Choices) == 0 {
			return "", fmt.Errorf("API returned empty response")
		}

		Log.Response(i+1, resp)

		assistantMsg := resp.Choices[0].Message
		// each message will append to the conversation history
		// the whole history, including current assistant message, will be sent to the API in the next iteration
		a.messages = append(a.messages, assistantMsg)

		// didn't call any tool, return the content as final answer
		if len(assistantMsg.ToolCalls) == 0 {
			return assistantMsg.Content, nil
		}

		Log.Info("%s", fmt.Sprintf("Iteration %d, assistant called %d tools", i+1, len(assistantMsg.ToolCalls)))

		// now handle the tool calls
		for _, toolCall := range assistantMsg.ToolCalls {
			Log.ToolCall(i+1, toolCall.Function.Name, toolCall.Function.Arguments)

			// now execute the tool and get the result
			var result string
			switch toolCall.Function.Name {
			case "bash":
				result, err = ExecuteBashCommand(toolCall.Function.Arguments)

			case "read_file":
				result, err = ExecuteReadFile(toolCall.Function.Arguments)

			case "edit_file":
				result, err = ExecuteEditFile(toolCall.Function.Arguments)

			default:
				result = fmt.Sprintf("Unknown tool: %s", toolCall.Function.Name)
			}
			if err != nil {
				result = fmt.Sprintf("Error executing tool: %v", err)
			}

			Log.ToolResult(i+1, toolCall.Function.Name, result)

			// append the tool result as a new message, alltogether send to the API again
			a.messages = append(a.messages, Message{
				Role:       "tool",
				Content:    result,
				ToolCallID: toolCall.ID,
			})
		}
	}
	return "", fmt.Errorf("exceeded max iterations without getting a final answer")
}

// the actual worker func, uses http
func (a *ChatAgent) sendRequest(request ChatRequest) (*ChatResponse, error) {
	jsonData, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("Marshal request failed: %v", err)
	}

	httpReq, err := http.NewRequest("POST", DeepSeekAPIURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create POST method failed: %v", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.client.apiKey)

	resp, err := a.client.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("send http request failed: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read resp Body failed: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned %d: %s", resp.StatusCode, string(body))
	}

	var chatResp ChatResponse
	err = json.Unmarshal(body, &chatResp)
	if err != nil {
		return nil, fmt.Errorf("Unmarshal resp body failed: %v", err)
	}

	return &chatResp, nil
}
