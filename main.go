package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"
)

const (
	DeepSeekAPIURL = "https://api.deepseek.com/v1/chat/completions"
	MODEL_NAME     = "deepseek-chat"
	TEMPERATURE    = 0.7
	MAX_TOKENS     = 2000
	MAX_ITERATIONS = 64
	API_TIMEOUT    = 180 * time.Second
)

var SessionPrompt = "You are a coding agent at " + os.Getenv("PWD") + ". Use tools to solve tasks. Act, don't explain. Reply with ZH-CN."

var APIKEY string
var SigChan chan os.Signal
var ReadChan chan string
var WriteChan chan string // ai response channel
var ErrChan chan error

var Client *ChatClient
var Session *ChatSession
var Agent *ChatAgent

var History []Message

type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
}

type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`

	Tools      []Tool      `json:"tools,omitempty"`
	ToolChoice interface{} `json:"tool_choice,omitempty"`

	Temperature float64 `json:"temperature,omitempty"`
	MaxTokens   int     `json:"max_tokens,omitempty"`
	Stream      bool    `json:"stream,omitempty"`
}

type ChatResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Choices []struct {
		Index        int     `json:"index"`
		Message      Message `json:"message"`
		FinishReason string  `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

type ChatClient struct {
	apiKey     string
	httpClient *http.Client
}

func NewChatClient(apiKey string) *ChatClient {
	return &ChatClient{
		apiKey: apiKey,
		httpClient: &http.Client{
			Timeout: API_TIMEOUT,
		},
	}
}

func (c *ChatClient) SendChatCompletion(messages []Message) (string, error) {
	request := ChatRequest{
		Model:       MODEL_NAME,
		Messages:    messages,
		Temperature: TEMPERATURE,
		MaxTokens:   MAX_TOKENS,
		Stream:      false,
	}

	jsonData, err := json.Marshal(request)
	if err != nil {
		return "", fmt.Errorf("marshal request failed: %v", err)
	}

	req, err := http.NewRequest("POST", DeepSeekAPIURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("create request failed: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("send request failed: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response failed: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API returned error: %s, status code: %d", string(body), resp.StatusCode)
	}

	var chatResponse ChatResponse
	err = json.Unmarshal(body, &chatResponse)
	if err != nil {
		return "", fmt.Errorf("unmarshal response failed: %v", err)
	}

	if len(chatResponse.Choices) == 0 {
		return "", fmt.Errorf("API returned empty response")
	}

	return chatResponse.Choices[0].Message.Content, nil
}

func (c *ChatClient) SendMessage(content string) (string, error) {
	messages := []Message{
		{
			Role:    "user",
			Content: content,
		},
	}
	return c.SendChatCompletion(messages)
}

func (c *ChatClient) SendMessageWithHistory(messages []Message) (string, error) {
	return c.SendChatCompletion(messages)
}

func init() {
	file, err := os.ReadFile(".apikey")
	if err != nil {
		fmt.Printf("read API key failed: %v\n", err)
		os.Exit(1)
	}
	APIKEY = string(bytes.TrimSpace(file))

	Client = NewChatClient(APIKEY)
	// Session = NewChatSession(Client, SessionPrompt)

	SigChan = make(chan os.Signal, 1)
	signal.Notify(SigChan, syscall.SIGINT, syscall.SIGTERM)

	ReadChan = make(chan string, 1)
	ErrChan = make(chan error, 1)
	WriteChan = make(chan string, 1)

	Agent = NewChatAgent(Client, SessionPrompt)

	strict := false
	Agent.RegisterTool(BashTool(strict))
	Agent.RegisterTool(FileReadTool(strict))
	Agent.RegisterTool(FileEditTool(strict))

	if err := InitLogger("claude_code.log", true); err != nil {
		fmt.Printf("init logger failed: %v\n", err)
		os.Exit(1)
	}
	Log.Info("Logger initialized")
}

func getCurrentHistory() []Message {
	if Agent != nil {
		return Agent.GetHistory()
	}
	if Session != nil {
		return Session.GetHistory()
	}
	return nil
}

func printCurrentHistory() {
	history := getCurrentHistory()

	fmt.Println("---------------------- DEBUG HISTORY ----------------------")
	if len(history) == 0 {
		fmt.Println("(empty)")
		fmt.Println("-----------------------------------------------------------")
		return
	}

	for i, msg := range history {
		fmt.Printf("[%d] role=%s", i, msg.Role)
		if msg.ToolCallID != "" {
			fmt.Printf(" tool_call_id=%s", msg.ToolCallID)
		}
		fmt.Println()
		if msg.Content != "" {
			fmt.Printf("    content: %s\n", msg.Content)
		}
		if len(msg.ToolCalls) > 0 {
			fmt.Printf("    tool_calls: %d\n", len(msg.ToolCalls))
		}
	}
	fmt.Println("-----------------------------------------------------------")
}

func exportCurrentHistoryToFile(filePath string) error {
	history := getCurrentHistory()
	jsonData, err := json.MarshalIndent(history, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal history failed: %v", err)
	}

	dir := filepath.Dir(filePath)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create directory failed: %v", err)
		}
	}

	if err := os.WriteFile(filePath, jsonData, 0644); err != nil {
		return fmt.Errorf("write history file failed: %v", err)
	}

	return nil
}

func readInput() (string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", fmt.Errorf("stdin is not a terminal")
	}

	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return "", fmt.Errorf("enable raw mode failed: %v", err)
	}
	defer func() {
		if restoreErr := term.Restore(int(os.Stdin.Fd()), oldState); restoreErr != nil {
			Log.Error(fmt.Errorf("restore terminal failed: %v", restoreErr))
		}
	}()

	reader := bufio.NewReader(os.Stdin)
	fmt.Print("> ")
	line := newLineBuffer()

	render := func() {
		content := line.String()
		fmt.Printf("\r\033[K> %s", content)
		tailWidth := line.tailDisplayWidth()
		if tailWidth > 0 {
			fmt.Printf("\033[%dD", tailWidth)
		}
	}

	for {
		r, _, readErr := reader.ReadRune()
		if readErr != nil {
			ErrChan <- readErr
			return "", readErr
		}

		switch r {
		case '\r', '\n':
			fmt.Print("\n")
			input := strings.TrimSpace(line.String())
			if strings.HasPrefix(input, "/debug") {
				parts := strings.Fields(input)
				if len(parts) == 1 && parts[0] == "/debug" {
					printCurrentHistory()
					return "", nil
				}

				if len(parts) == 2 && parts[0] == "/debug" {
					if err := exportCurrentHistoryToFile(parts[1]); err != nil {
						fmt.Printf("export debug history failed: %v\n", err)
					} else {
						fmt.Printf("debug history exported to: %s\n", parts[1])
					}
					return "", nil
				}
			}
			return input, nil
		case 127, '\b':
			line.Backspace()
			render()
		case 1:
			line.MoveToStart()
			render()
		case 5:
			line.MoveToEnd()
			render()
		case 3:
			return "", fmt.Errorf("input interrupted")
		case 27:
			next, _, nextErr := reader.ReadRune()
			if nextErr != nil {
				ErrChan <- nextErr
				return "", nextErr
			}
			if next != '[' {
				continue
			}

			direction, _, directionErr := reader.ReadRune()
			if directionErr != nil {
				ErrChan <- directionErr
				return "", directionErr
			}

			switch direction {
			case 'D':
				line.MoveLeft()
				render()
			case 'C':
				line.MoveRight()
				render()
			case '3':
				tilde, _, tildeErr := reader.ReadRune()
				if tildeErr != nil {
					ErrChan <- tildeErr
					return "", tildeErr
				}
				if tilde == '~' {
					line.Delete()
					render()
				}
			}
		default:
			if r >= 32 && r != 127 {
				line.Insert(r)
				render()
			}
		}
	}
}

func handleSignals() {
	for {
		sig, ok := <-SigChan
		if !ok {
			break // chan was closed
		}
		Log.Info(fmt.Sprintf("Received signal:%v, bye...", sig))
		os.Exit(0)
	}
}

func session_loop() {
	for {
		line, err := readInput()
		if err != nil {
			Log.Error(fmt.Errorf("read input failed: %v", err))
			os.Exit(1)
		}
		if line == "" {
			continue
		}
		resp, err := Session.Send(line)
		if err != nil {
			Log.Error(fmt.Errorf("send message failed: %v", err))
			os.Exit(1)
		}
		fmt.Println("-----------------------------")
		fmt.Printf("%s\n", resp)
		fmt.Println("-----------------------------")
		// exec command
	}
}

func agent_loop() {
	Log.Info("Starting Agent Loop")
	for {
		line, err := readInput()
		if err != nil {
			Log.Error(fmt.Errorf("read input failed: %v", err))
			os.Exit(1)
		}

		if line == "" {
			continue
		}

		Log.Info("User input: " + line)

		// using max iteration to prevent infinite loop
		// in case of agent making wrong tool calls and keep calling itself
		resp, err := Agent.Send(line, MAX_ITERATIONS)
		if err != nil {
			Log.Error(fmt.Errorf("agent execution failed: %v", err))
			os.Exit(1)
		}

		fmt.Println("--------------------------------------------------------")
		fmt.Printf("%s\n", resp)
		fmt.Println("--------------------------------------------------------")
	}
}

func main() {
	go handleSignals()
	agent_loop()
}
