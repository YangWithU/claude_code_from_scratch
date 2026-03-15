package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type ToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function ToolCallFunction `json:"function"`
}

type ToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Parameters  interface{} `json:"parameters"`
	Strict      *bool       `json:"strict,omitempty"` // 是否启用严格模式 [citation:2]
}

type ToolChoice struct {
	Type     string             `json:"type"`
	Function ToolChoiceFunction `json:"function,omitempty"`
}

type ToolChoiceFunction struct {
	Name string `json:"name"`
}

func createJSONSchema(properties map[string]interface{}, required []string) map[string]interface{} {
	schema := map[string]interface{}{
		"type":       "object",
		"properties": properties,
		"required":   required,
	}

	// scrict mode, need to set additionalProperties
	if len(required) > 0 {
		schema["additionalProperties"] = false
	}

	return schema
}

func BashTool(strict bool) Tool {
	properties := map[string]interface{}{
		"command": map[string]interface{}{
			"type":        "string",
			"description": "shell command to execute",
		},
		"timeout": map[string]interface{}{
			"type":        "number",
			"description": "Command timeout, defaults to 30 second",
		},
		"working_dir": map[string]interface{}{
			"type":        "string",
			"description": "working directory, defaults to current working directory",
		},
	}

	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "bash",
			Description: "Run a shell command.",
			Parameters:  createJSONSchema(properties, []string{"command"}),
			Strict:      &strict,
		},
	}
}

func FileReadTool(strict bool) Tool {
	parameters := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "file path to read(absolute path or relative path to current working directory)",
			},
			"start_line": map[string]interface{}{
				"type":        "number",
				"description": "the line number to start reading from, defaults to 1",
				"minimum":     1,
			},
			"end_line": map[string]interface{}{
				"type":        "number",
				"description": "the line number to end reading, defaults to the end of file",
				"minimum":     1,
			},
		},
		"required":             []string{"path"},
		"additionalProperties": false, // strict mode, prohibit extra parameters
	}

	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "read_file",
			Description: "Read the content of a file. Can specify start_line and end_line to read part of the file. Lines are counted starting from 1.",
			Parameters:  parameters,
			Strict:      &strict,
		},
	}
}

func ExecuteBashCommand(argumentsJSON string) (string, error) {
	var args struct {
		Command    string `json:"command"`
		Timeout    int    `json:"timeout"`
		WorkingDir string `json:"working_dir"`
	}

	if err := json.Unmarshal([]byte(argumentsJSON), &args); err != nil {
		return "", fmt.Errorf("invalid command arguments: %v", err)
	}

	dangerousCommands := []string{"rm -rf /", "mkfs", "dd if=", ">:",
		"sudo", "chmod 777 /", "wget", "curl", "nc", "nmap"}

	lowerCmd := strings.ToLower(args.Command)
	for _, cmd := range dangerousCommands {
		if strings.Contains(lowerCmd, cmd) {
			return "", fmt.Errorf("dangerous commands are prohibited")
		}
	}

	cmd := exec.Command("bash", "-c", args.Command)

	if args.WorkingDir != "" {
		cmd.Dir = args.WorkingDir
	}

	if args.Timeout <= 0 {
		args.Timeout = 30
	}

	var stdout, stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = &stdout

	err := cmd.Start()
	if err != nil {
		return "", fmt.Errorf("command start failed")
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		if err != nil {
			// it's the command which fails, so return execute status
			return fmt.Sprintf("command execute failed. error: %v\nStderr: %s", err, stderr.String()), nil
		}
	case <-time.After(time.Duration(args.Timeout) * time.Second):
		cmd.Process.Kill()
		return "", fmt.Errorf("Command execution timed out(elapsed %d seconds)", args.Timeout)
	}

	// construct cmd result to API
	result := map[string]interface{}{
		"command": args.Command,
		"stdout":  stdout.String(),
		"stderr":  stderr.String(),
		"success": true,
	}

	jsonResult, _ := json.MarshalIndent(result, "", "  ")
	return string(jsonResult), nil
}

// errors from tool execution should not break the whole agent
// so we return error as string in the result, and let the agent decide how to use it
func ExecuteReadFile(argumentsJSON string) (string, error) {
	var args struct {
		Path      string `json:"path"`
		StartLine int    `json:"start_line"`
		EndLine   int    `json:"end_line"`
	}

	if err := json.Unmarshal([]byte(argumentsJSON), &args); err != nil {
		return "", fmt.Errorf("invalid command arguments: %v", err)
	}

	if args.StartLine <= 0 {
		args.StartLine = 1
	}

	if args.Path == "" {
		return "", fmt.Errorf("file path is required")
	}

	cleanPath := filepath.Clean(args.Path)
	if strings.Contains(cleanPath, "..") || strings.HasPrefix(cleanPath, "../") || strings.HasPrefix(cleanPath, "/..") {
		return "", fmt.Errorf("such path traversal is prohibited")
	}

	// TODO: can add more validation here
	// like prohibit reading sensitive files such as /etc/passwd, or limit the file size to read, etc.
	// and make it configurable in a config file in the future

	info, err := os.Stat(cleanPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("file does not exist: %s", err)
		}
		return "", fmt.Errorf("failed to access file: %v", err)
	}

	if info.IsDir() {
		return "", fmt.Errorf("path is a directory, not a file")
	}

	file, err := os.Open(cleanPath)
	if err != nil {
		return "", fmt.Errorf("failed to open file: %v", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	var lines []string
	lineNum := 1
	start := args.StartLine
	end := args.EndLine

	for scanner.Scan() {
		if lineNum >= start && (end == 0 || lineNum <= end) {
			lines = append(lines, scanner.Text())
		}
		if end != 0 && lineNum > end {
			break
		}
		lineNum++
	}

	// "end" not specified, read to the end of file, so set end to total lines
	if end == 0 {
		end = lineNum - 1
	}

	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("error reading file: %v", err)
	}

	if len(lines) == 0 {
		return fmt.Sprintf(`{"warning": "No content found in the specified line range [%d, %d]"}`, args.StartLine, lineNum-1), nil
	}

	result := map[string]interface{}{
		"path":        cleanPath,
		"total_lines": lineNum - 1,
		"start_line":  start,
		"end_line":    end,
		"content":     strings.Join(lines, "\n"),
		"success":     true,
	}

	jsonResult, _ := json.MarshalIndent(result, "", "  ")
	return string(jsonResult), nil
}
