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

func FileEditTool(strict bool) Tool {
	parameters := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "file path to edit (absolute path or relative path to current working directory). File must exist.",
			},
			"old_string": map[string]interface{}{
				"type":        "string",
				"description": "exact text to find and replace (string replacement mode). Must match exactly once.",
			},
			"new_string": map[string]interface{}{
				"type":        "string",
				"description": "replacement text (string replacement mode). Empty string deletes the matched text.",
			},
			"start_line": map[string]interface{}{
				"type":        "number",
				"description": "starting line number, 1-indexed (line range mode).",
				"minimum":     1,
			},
			"end_line": map[string]interface{}{
				"type":        "number",
				"description": "ending line number, inclusive, 1-indexed (line range mode).",
				"minimum":     1,
			},
			"new_content": map[string]interface{}{
				"type":        "string",
				"description": "replacement content for the line range (line range mode). Empty string deletes the lines.",
			},
		},
		"required":             []string{"path"},
		"additionalProperties": false,
	}

	return Tool{
		Type: "function",
		Function: ToolFunction{
			Name:        "edit_file",
			Description: "Edit a file using string replacement or line range replacement. String mode: provide old_string and new_string. Line range mode: provide start_line, end_line, and new_content. Modes are mutually exclusive. old_string must match exactly once.",
			Parameters:  parameters,
			Strict:      &strict,
		},
	}
}

func ExecuteEditFile(argumentsJSON string) (string, error) {
	var args struct {
		Path       string  `json:"path"`
		OldString  *string `json:"old_string"`
		NewString  *string `json:"new_string"`
		StartLine  int     `json:"start_line"`
		EndLine    int     `json:"end_line"`
		NewContent *string `json:"new_content"`
	}

	if err := json.Unmarshal([]byte(argumentsJSON), &args); err != nil {
		return "", fmt.Errorf("invalid command arguments: %v", err)
	}

	isStringMode := args.OldString != nil
	isLineMode := args.StartLine > 0

	if isStringMode && isLineMode {
		return "", fmt.Errorf("old_string and start_line are mutually exclusive, use one mode at a time")
	}
	if !isStringMode && !isLineMode {
		return "", fmt.Errorf("must provide either old_string (string replacement mode) or start_line (line range mode)")
	}

	if args.Path == "" {
		return "", fmt.Errorf("file path is required")
	}
	cleanPath := filepath.Clean(args.Path)
	if strings.Contains(cleanPath, "..") || strings.HasPrefix(cleanPath, "../") || strings.HasPrefix(cleanPath, "/..") {
		return "", fmt.Errorf("such path traversal is prohibited")
	}

	info, err := os.Stat(cleanPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("file does not exist: %s", cleanPath)
		}
		return "", fmt.Errorf("failed to access file: %v", err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("path is a directory, not a file")
	}
	originalMode := info.Mode()

	contentBytes, err := os.ReadFile(cleanPath)
	if err != nil {
		return "", fmt.Errorf("failed to read file: %v", err)
	}
	oldContent := string(contentBytes)

	var newContent string

	if isStringMode {
		count := strings.Count(oldContent, *args.OldString)
		if count == 0 {
			return `{"error": "old_string not found in file", "success": false}`, nil
		}
		if count > 1 {
			return fmt.Sprintf(`{"error": "old_string matches %d times, must be unique. Include more surrounding context to make it unique.", "success": false}`, count), nil
		}
		newStr := ""
		if args.NewString != nil {
			newStr = *args.NewString
		}
		newContent = strings.Replace(oldContent, *args.OldString, newStr, 1)
	} else {
		lines := strings.Split(oldContent, "\n")
		totalLines := len(lines)
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			totalLines = len(lines) - 1
		}

		if args.StartLine > totalLines {
			return fmt.Sprintf(`{"error": "start_line %d exceeds total lines %d", "success": false}`, args.StartLine, totalLines), nil
		}
		endLine := args.EndLine
		if endLine == 0 {
			endLine = args.StartLine
		}
		if endLine < args.StartLine {
			return fmt.Sprintf(`{"error": "end_line %d is less than start_line %d", "success": false}`, endLine, args.StartLine), nil
		}
		if endLine > totalLines {
			endLine = totalLines
		}

		replacement := []string{}
		if args.NewContent != nil && *args.NewContent != "" {
			replacement = strings.Split(*args.NewContent, "\n")
		}

		newLines := make([]string, 0, len(lines))
		newLines = append(newLines, lines[:args.StartLine-1]...)
		newLines = append(newLines, replacement...)
		newLines = append(newLines, lines[endLine:]...)
		newContent = strings.Join(newLines, "\n")
	}

	if err := os.WriteFile(cleanPath, []byte(newContent), originalMode); err != nil {
		return "", fmt.Errorf("failed to write file: %v", err)
	}

	diff := generateDiff(cleanPath, oldContent, newContent)

	editResult := map[string]interface{}{
		"path":    cleanPath,
		"success": true,
		"diff":    diff,
	}
	jsonResult, _ := json.MarshalIndent(editResult, "", "  ")
	return string(jsonResult), nil
}

// generateDiff produces a simplified unified diff between oldContent and newContent.
func generateDiff(filePath, oldContent, newContent string) string {
	if oldContent == newContent {
		return fmt.Sprintf("--- %s\n(no changes)\n", filePath)
	}

	oldLines := strings.Split(oldContent, "\n")
	newLines := strings.Split(newContent, "\n")

	diffStart := 0
	minLen := len(oldLines)
	if len(newLines) < minLen {
		minLen = len(newLines)
	}
	for diffStart < minLen && oldLines[diffStart] == newLines[diffStart] {
		diffStart++
	}

	oldEnd := len(oldLines) - 1
	newEnd := len(newLines) - 1
	for oldEnd > diffStart && newEnd > diffStart && oldLines[oldEnd] == newLines[newEnd] {
		oldEnd--
		newEnd--
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("--- %s\n", filePath))

	contextBefore := diffStart - 1
	oldStart1 := diffStart + 1
	if contextBefore >= 0 {
		oldStart1 = diffStart
	}
	oldCount := oldEnd - diffStart + 1
	newCount := newEnd - diffStart + 1
	if contextBefore >= 0 {
		oldCount++
		newCount++
	}
	hasContextAfter := oldEnd+1 < len(oldLines) && newEnd+1 < len(newLines)
	if hasContextAfter {
		oldCount++
		newCount++
	}

	sb.WriteString(fmt.Sprintf("@@ -%d,%d +%d,%d @@\n", oldStart1, oldCount, oldStart1, newCount))

	if contextBefore >= 0 {
		sb.WriteString(fmt.Sprintf(" %s\n", oldLines[contextBefore]))
	}
	for i := diffStart; i <= oldEnd; i++ {
		sb.WriteString(fmt.Sprintf("-%s\n", oldLines[i]))
	}
	for i := diffStart; i <= newEnd; i++ {
		sb.WriteString(fmt.Sprintf("+%s\n", newLines[i]))
	}
	if hasContextAfter {
		sb.WriteString(fmt.Sprintf(" %s\n", oldLines[oldEnd+1]))
	}

	return sb.String()
}
