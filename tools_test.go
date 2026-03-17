package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// Helper function to create a test file with given content and return its path
func createTestFile(t *testing.T, content string) string {
	tmpDir := t.TempDir()
	filePath := fmt.Sprintf("%s/test.txt", tmpDir)
	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}
	return filePath
}

// Helper function to parse JSON response
func parseJSONResult(t *testing.T, jsonStr string) map[string]interface{} {
	var result map[string]interface{}
	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		t.Fatalf("failed to parse JSON result: %v", err)
	}
	return result
}

// Helper function to read file content
func readFileContent(t *testing.T, filePath string) string {
	content, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	return string(content)
}

func TestExecuteEditFile(t *testing.T) {
	t.Run("StringReplace_HappyPath", func(t *testing.T) {
		filePath := createTestFile(t, "line1\nfoo bar\nline3\n")
		args := fmt.Sprintf(`{"path": %q, "old_string": "foo bar", "new_string": "baz qux"}`, filePath)

		result, err := ExecuteEditFile(args)

		// Verify no error
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		// Parse result JSON
		parsed := parseJSONResult(t, result)
		if success, ok := parsed["success"].(bool); !ok || !success {
			t.Errorf("expected success=true, got %v", parsed["success"])
		}

		// Check diff exists
		if diff, ok := parsed["diff"].(string); !ok || diff == "" {
			t.Errorf("expected non-empty diff, got %v", parsed["diff"])
		}

		// Verify file content is correct
		content := readFileContent(t, filePath)
		if !strings.Contains(content, "baz qux") {
			t.Errorf("expected file to contain 'baz qux', got: %s", content)
		}
		if strings.Contains(content, "foo bar") {
			t.Errorf("expected file to NOT contain 'foo bar', got: %s", content)
		}
	})

	t.Run("StringReplace_NotFound", func(t *testing.T) {
		filePath := createTestFile(t, "line1\nline2\nline3\n")
		args := fmt.Sprintf(`{"path": %q, "old_string": "NOTEXIST", "new_string": "anything"}`, filePath)

		result, err := ExecuteEditFile(args)

		// Should contain error indication
		resultLower := strings.ToLower(result)
		hasError := strings.Contains(resultLower, "not found") || err != nil
		if !hasError {
			t.Errorf("expected error about 'not found', got result: %s, err: %v", result, err)
		}
	})

	t.Run("StringReplace_MultipleMatches", func(t *testing.T) {
		filePath := createTestFile(t, "foo\nfoo\nfoo\n")
		args := fmt.Sprintf(`{"path": %q, "old_string": "foo", "new_string": "bar"}`, filePath)

		result, err := ExecuteEditFile(args)

		// Should contain error about multiple matches
		resultLower := strings.ToLower(result)
		hasError := strings.Contains(resultLower, "matches") || strings.Contains(resultLower, "multiple") || err != nil
		if !hasError {
			t.Errorf("expected error about multiple matches, got result: %s, err: %v", result, err)
		}
	})

	t.Run("StringReplace_EmptyNewString", func(t *testing.T) {
		filePath := createTestFile(t, "line1\nDELETE_ME\nline3\n")
		args := fmt.Sprintf(`{"path": %q, "old_string": "DELETE_ME", "new_string": ""}`, filePath)

		result, err := ExecuteEditFile(args)

		// Verify no error
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		// Parse result JSON
		parsed := parseJSONResult(t, result)
		if success, ok := parsed["success"].(bool); !ok || !success {
			t.Errorf("expected success=true, got %v", parsed["success"])
		}

		// Verify file content does not contain deleted text
		content := readFileContent(t, filePath)
		if strings.Contains(content, "DELETE_ME") {
			t.Errorf("expected file to NOT contain 'DELETE_ME', got: %s", content)
		}
	})

	t.Run("StringReplace_MultilineMatch", func(t *testing.T) {
		filePath := createTestFile(t, "line1\nstart\nmiddle\nend\nline5\n")
		args := fmt.Sprintf(`{"path": %q, "old_string": "start\nmiddle\nend", "new_string": "replaced"}`, filePath)

		result, err := ExecuteEditFile(args)

		// Verify no error
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		// Parse result JSON
		parsed := parseJSONResult(t, result)
		if success, ok := parsed["success"].(bool); !ok || !success {
			t.Errorf("expected success=true, got %v", parsed["success"])
		}

		// Verify file content
		content := readFileContent(t, filePath)
		if !strings.Contains(content, "replaced") {
			t.Errorf("expected file to contain 'replaced', got: %s", content)
		}
		if strings.Contains(content, "middle") {
			t.Errorf("expected file to NOT contain 'middle', got: %s", content)
		}
	})

	t.Run("LineRange_HappyPath", func(t *testing.T) {
		filePath := createTestFile(t, "line1\nline2\nline3\nline4\nline5\n")
		args := fmt.Sprintf(`{"path": %q, "start_line": 2, "end_line": 4, "new_content": "NEW"}`, filePath)

		result, err := ExecuteEditFile(args)

		// Verify no error
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		// Parse result JSON
		parsed := parseJSONResult(t, result)
		if success, ok := parsed["success"].(bool); !ok || !success {
			t.Errorf("expected success=true, got %v", parsed["success"])
		}

		// Verify file content
		content := readFileContent(t, filePath)
		if !strings.Contains(content, "NEW") {
			t.Errorf("expected file to contain 'NEW', got: %s", content)
		}
		if strings.Contains(content, "line3") {
			t.Errorf("expected file to NOT contain 'line3', got: %s", content)
		}
	})

	t.Run("LineRange_StartLineExceedsTotal", func(t *testing.T) {
		filePath := createTestFile(t, "line1\nline2\n")
		args := fmt.Sprintf(`{"path": %q, "start_line": 99, "end_line": 100, "new_content": "x"}`, filePath)

		result, err := ExecuteEditFile(args)

		// Should contain error about line number
		resultLower := strings.ToLower(result)
		hasError := strings.Contains(resultLower, "line") || err != nil
		if !hasError {
			t.Errorf("expected error about line number, got result: %s, err: %v", result, err)
		}
	})

	t.Run("LineRange_EndLineLessThanStartLine", func(t *testing.T) {
		filePath := createTestFile(t, "line1\nline2\nline3\n")
		args := fmt.Sprintf(`{"path": %q, "start_line": 3, "end_line": 1, "new_content": "x"}`, filePath)

		result, err := ExecuteEditFile(args)

		// Should contain error
		resultLower := strings.ToLower(result)
		hasError := strings.Contains(resultLower, "error") || strings.Contains(resultLower, "invalid") || err != nil
		if !hasError {
			t.Errorf("expected error, got result: %s, err: %v", result, err)
		}
	})

	t.Run("LineRange_EmptyNewContent", func(t *testing.T) {
		filePath := createTestFile(t, "line1\nline2\nline3\nline4\n")
		args := fmt.Sprintf(`{"path": %q, "start_line": 2, "end_line": 3, "new_content": ""}`, filePath)

		result, err := ExecuteEditFile(args)

		// Verify no error
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		// Parse result JSON
		parsed := parseJSONResult(t, result)
		if success, ok := parsed["success"].(bool); !ok || !success {
			t.Errorf("expected success=true, got %v", parsed["success"])
		}

		// Verify file content
		content := readFileContent(t, filePath)
		if strings.Contains(content, "line2") {
			t.Errorf("expected file to NOT contain 'line2', got: %s", content)
		}
		if strings.Contains(content, "line3") {
			t.Errorf("expected file to NOT contain 'line3', got: %s", content)
		}
	})

	t.Run("Validation_FileNotExist", func(t *testing.T) {
		args := `{"path": "/tmp/definitely_does_not_exist_abc123_xyz.txt", "old_string": "x", "new_string": "y"}`

		result, err := ExecuteEditFile(args)

		// Should contain error about file not existing
		resultLower := strings.ToLower(result)
		hasError := strings.Contains(resultLower, "not exist") || strings.Contains(resultLower, "does not exist") || err != nil
		if !hasError {
			t.Errorf("expected error about file not existing, got result: %s, err: %v", result, err)
		}
	})

	t.Run("Validation_PathIsDirectory", func(t *testing.T) {
		dirPath := t.TempDir()
		args := fmt.Sprintf(`{"path": %q, "old_string": "x", "new_string": "y"}`, dirPath)

		result, err := ExecuteEditFile(args)

		// Should contain error about directory
		resultLower := strings.ToLower(result)
		hasError := strings.Contains(resultLower, "directory") || err != nil
		if !hasError {
			t.Errorf("expected error about directory, got result: %s, err: %v", result, err)
		}
	})

	t.Run("Validation_PathTraversal", func(t *testing.T) {
		args := `{"path": "../some_evil_path", "old_string": "x", "new_string": "y"}`

		result, err := ExecuteEditFile(args)

		// Should contain error about traversal or prohibited
		resultLower := strings.ToLower(result)
		hasError := strings.Contains(resultLower, "traversal") || strings.Contains(resultLower, "prohibited") || err != nil
		if !hasError {
			t.Errorf("expected error about path traversal, got result: %s, err: %v", result, err)
		}
	})

	t.Run("Validation_BothModesProvided", func(t *testing.T) {
		filePath := createTestFile(t, "line1\nline2\nline3\n")
		args := fmt.Sprintf(`{"path": %q, "old_string": "x", "start_line": 1}`, filePath)

		result, err := ExecuteEditFile(args)

		// Should contain error about mutual exclusion
		resultLower := strings.ToLower(result)
		hasError := strings.Contains(resultLower, "both") || strings.Contains(resultLower, "mutually") || strings.Contains(resultLower, "exclusive") || err != nil
		if !hasError {
			t.Errorf("expected error about mutual exclusion, got result: %s, err: %v", result, err)
		}
	})

	t.Run("Validation_NeitherModeProvided", func(t *testing.T) {
		filePath := createTestFile(t, "line1\nline2\nline3\n")
		args := fmt.Sprintf(`{"path": %q}`, filePath)

		result, err := ExecuteEditFile(args)

		// Should contain error about needing to specify mode
		resultLower := strings.ToLower(result)
		hasError := strings.Contains(resultLower, "mode") || strings.Contains(resultLower, "specify") || err != nil
		if !hasError {
			t.Errorf("expected error about needing to specify mode, got result: %s, err: %v", result, err)
		}
	})
}
