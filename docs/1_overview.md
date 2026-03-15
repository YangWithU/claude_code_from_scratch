# Agent 工作流程与消息交互示例

## 1. 初始化 (Init)

Agent 启动时，会初始化一个 `ChatAgent` 实例。此时 `messages` 数组中包含且仅包含一条系统提示词（System Prompt）。

**Backend Code:**
```go
Agent := NewChatAgent(Client, SessionPrompt)
// SessionPrompt = "You are a coding agent at [PWD]. Use bash to solve tasks. Act, don't explain. Reply with ZH-CN."
```

**Messages State:**
```json
[
  {
    "role": "system",
    "content": "You are a coding agent at /home/yang/claude_code_from_scratch. Use bash to solve tasks. Act, don't explain. Reply with ZH-CN."
  }
]
```

## 2. 用户输入 (User Input)

用户输入任务指令："请帮我创建一个名为test.txt的文件，并写入内容'Hello, DeepSeek!'，然后显示文件内容。"

Agent 将此消息追加到 `messages` 数组中，并开始第一次 API 调用。

## 3. 交互迭代 (Iteration 1)

**Request Payload (发送给 API 的消息):**
```json
{
  "model": "deepseek-chat",
  "messages": [
    {
      "role": "system",
      "content": "..."
    },
    {
      "role": "user",
      "content": "请帮我创建一个名为test.txt的文件，并写入内容'Hello, DeepSeek!'，然后显示文件内容。"
    }
  ],
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "bash",
        "description": "Run a shell command.",
        "parameters": {
          "type": "object",
          "properties": {
             "command": { "type": "string", "description": "shell command to execute" },
             "timeout": { "type": "number", "description": "Command timeout, defaults to 30 second" },
             "working_dir": { "type": "string", "description": "working directory, defaults to current working directory" }
          },
          "required": ["command"],
          "additionalProperties": false
        },
        "strict": false
      }
    }
  ],
  "tool_choice": "auto",
  "temperature": 0.7,
  "max_tokens": 2000
}
```

**API Response (从 API 接收的响应):**
模型决定调用 `bash` 工具来创建文件。
```json
{
  "role": "assistant",
  "content": "",
  "tool_calls": [
    {
      "id": "call_00_mZmB3dQcQD8Rf7btjAKIjqD6",
      "type": "function",
      "function": {
        "name": "bash",
        "arguments": "{\"command\": \"echo 'Hello, DeepSeek!' > test.txt\"}"
      }
    }
  ]
}
```

Agent 收到响应后，解析 `tool_calls`，执行命令 `echo 'Hello, DeepSeek!' > test.txt`。
执行结果被封装为 `tool` 类型的消息，追加到历史记录中。

## 4. 交互迭代 (Iteration 2)

**Request Payload:**
此时发送给 API 的消息包含了之前的对话历史以及工具调用的结果。
```json
{
  "model": "deepseek-chat",
  "messages": [
    { "role": "system", "content": "..." },
    { "role": "user", "content": "..." },
    {
      "role": "assistant",
      "content": "",
      "tool_calls": [
        {
          "id": "call_00_mZmB3dQcQD8Rf7btjAKIjqD6",
          "type": "function",
          "function": { "name": "bash", "arguments": "..." }
        }
      ]
    },
    {
      "role": "tool",
      "tool_call_id": "call_00_mZmB3dQcQD8Rf7btjAKIjqD6",
      "content": "{\n  \"command\": \"echo 'Hello, DeepSeek!' > test.txt\",\n  \"stdout\": \"\",\n  \"stderr\": \"\",\n  \"success\": true\n}"
    }
  ],
  "tools": [ ... ]
}
```

**API Response:**
模型根据上一步的执行结果（文件已创建），决定下一步动作：读取文件内容。
```json
{
  "role": "assistant",
  "content": "",
  "tool_calls": [
    {
      "id": "call_00_xY68ZO9a0fUbRzaAf5vvoWAo",
      "type": "function",
      "function": {
        "name": "bash",
        "arguments": "{\"command\": \"cat test.txt\"}"
      }
    }
  ]
}
```

Agent 再次执行命令 `cat test.txt`，并将结果追加到历史记录。

## 5. 交互迭代 (Iteration 3)

**Request Payload:**
```json
{
  "model": "deepseek-chat",
  "messages": [
    ... (前 4 条消息),
    {
      "role": "assistant",
      "content": "",
      "tool_calls": [
        {
          "id": "call_00_xY68ZO9a0fUbRzaAf5vvoWAo",
          "type": "function",
          "function": { "name": "bash", "arguments": "{\"command\": \"cat test.txt\"}" }
        }
      ]
    },
    {
      "role": "tool",
      "tool_call_id": "call_00_xY68ZO9a0fUbRzaAf5vvoWAo",
      "content": "{\n  \"command\": \"cat test.txt\",\n  \"stdout\": \"Hello, DeepSeek!\\n\",\n  \"stderr\": \"\",\n  \"success\": true\n}"
    }
  ],
  "tools": [ ... ]
}
```

**API Response:**
模型根据 `cat` 命令的输出，确认任务已完成，并生成最终回复。
```json
{
  "role": "assistant",
  "content": "文件 test.txt 已成功创建，内容为 'Hello, DeepSeek!'。文件内容显示如上。",
  "tool_calls": [] 
}
```

Agent 检测到 `tool_calls` 为空，认为任务结束，将 `content` 返回给用户。


