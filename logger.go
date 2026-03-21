package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/term"
)

type LogType string

const (
	LogTypeSystem     LogType = "SYSTEM"
	LogTypeUser       LogType = "USER"
	LogTypeIterReq    LogType = "ITER_REQ"
	LogTypeIterResp   LogType = "ITER_RESP"
	LogTypeToolCall   LogType = "TOOL_CALL"
	LogTypeToolResult LogType = "TOOL_RESULT"
	LogTypeError      LogType = "ERROR"
	LogTypeInfo       LogType = "INFO"
)

const MAX_TOOL_DISPLAY_LEN = 256

type Logger struct {
	consoleWriter io.Writer
	fileWriter    io.Writer
	debug         bool
}

var Log *Logger

func InitLogger(logPath string, debug bool) error {
	var fileWriter io.Writer
	if logPath != "" {
		f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		fileWriter = f
	}

	Log = &Logger{
		consoleWriter: os.Stdout,
		fileWriter:    fileWriter,
		debug:         debug,
	}
	return nil
}

func (l *Logger) write(logType LogType, iter int, summary string, detail interface{}) {
	ts := time.Now().Format("2006-01-02 15:04:05")
	lineEnding := "\n"
	if file, ok := l.consoleWriter.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		lineEnding = "\r\n"
	}

	// Console output: Concise
	prefix := fmt.Sprintf("[%s] [%s]", ts, logType)
	if iter > 0 {
		prefix += fmt.Sprintf(" [ITER:%d]", iter)
	}

	if logType == LogTypeError {
		fmt.Fprintf(l.consoleWriter, "\033[31m%s %s\033[0m%s", prefix, summary, lineEnding)
	} else {
		// print to stdout for info
		fmt.Fprintf(l.consoleWriter, "%s %s%s", prefix, summary, lineEnding)
	}

	// File output: Detailed JSON
	if l.fileWriter != nil {
		entry := map[string]interface{}{
			"timestamp": ts,
			"type":      logType,
			"iter":      iter,
			"summary":   summary,
			"detail":    detail,
		}

		bytes, err := json.Marshal(entry)
		if err == nil {
			fmt.Fprintf(l.fileWriter, "%s\n", string(bytes))
		}
	}
}

func (l *Logger) Info(msg string, args ...interface{}) {
	l.write(LogTypeInfo, 0, fmt.Sprintf(msg, args...), nil)
}

func (l *Logger) Error(err string, args ...interface{}) {
	l.write(LogTypeError, 0, fmt.Sprintf(err, args...), nil)
}

func (l *Logger) Request(iter int, req ChatRequest) {
	summary := fmt.Sprintf("Sending request with %d messages", len(req.Messages))
	l.write(LogTypeIterReq, iter, summary, req)
}

func (l *Logger) Response(iter int, resp *ChatResponse) {
	summary := fmt.Sprintf("Received response. ID: %s, FinishReason: %s", resp.ID, resp.Choices[0].FinishReason)
	l.write(LogTypeIterResp, iter, summary, resp)
}

func (l *Logger) ToolCall(iter int, toolName string, args string) {
	summary := fmt.Sprintf("Tool Call: %s", toolName)
	l.write(LogTypeToolCall, iter, summary, map[string]string{
		"tool": toolName,
		"args": args,
	})
}

func (l *Logger) ToolResult(iter int, toolName string, result string) {
	// Truncate result for summary if too long
	displayResult := result
	if len(displayResult) > MAX_TOOL_DISPLAY_LEN {
		displayResult = displayResult[:MAX_TOOL_DISPLAY_LEN] + "..."
	}
	summary := fmt.Sprintf("Tool Result: %s => %s", toolName, displayResult)
	l.write(LogTypeToolResult, iter, summary, map[string]string{
		"tool":   toolName,
		"result": result,
	})
}
