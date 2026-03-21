

```python
def agent_run(user_goal: str):
    # 第一步：规划模块上场，把目标拆成步骤列表
    plan = llm.plan(user_goal)

    memory = []  # 短期记忆，用来存每一步的中间结果

    for step in plan:
        # 第二步：LLM 核心做决策，这一步该怎么做？
        action = llm.decide(
            step=step,
            history=memory,                    # 把短期记忆传进去，让它知道之前做了什么
            long_term=vector_db.search(step)   # 从长期记忆里捞出相关历史
        )

        if action.type == "tool_call":
            # 第三步：工具系统负责真正执行
            result = tools.execute(action.tool_name, action.args)
            memory.append({"step": step, "result": result})  # 执行结果存入短期记忆

        elif action.type == "final_answer":
            return action.content  # LLM 判断任务完成，返回最终答案
```


# How it works?

--- page 2 ---

啥意思？我们来看deepseek文档怎么说的：

> DeepSeek /chat/completions API 是一个“无状态” API，即服务端不记录用户请求的上下文，用户在每次请求时，需将之前所有对话历史拼接好后，传递给对话 API。

关键词：无状态、每次对话全量发送对话历史

--- page 3 ---

在第一轮请求时，传递给 API 的 messages 为：

例如：
[
    {"role": "user", "content": "What's the highest mountain in the world?"}
]

在第二轮请求时：

    要将第一轮中模型的输出添加到 messages 末尾
    将新的提问添加到 messages 末尾

最终传递给 API 的 messages 为：

[
    {"role": "user", "content": "What's the highest mountain in the world?"},
    {"role": "assistant", "content": "The highest mountain in the world is Mount Everest."},
    {"role": "user", "content": "What is the second?"}
]

![alt text](image.png)

--- page 4 ---

好的，那么我们现在知道如何与大模型多轮对话了，那么市面上说的 agent 是什么呢？如何实现呢？

先上图：

```python
def agent_run(user_goal: str):
    # 第一步：规划模块上场，把目标拆成步骤列表
    plan = llm.plan(user_goal)

    memory = []  # 短期记忆，用来存每一步的中间结果

    for step in plan:
        # 第二步：LLM 核心做决策，这一步该怎么做？
        # 决策完成后生成下一步的 action
        # 有两种结果：要么调用工具，要么返回最终答案
        action = llm.decide(
            step=step,
            history=memory                    # 把短期记忆传进去，让它知道之前做了什么
        )

        if action.type == "tool_call":
            # 第三步：工具系统负责真正执行
            result = tools.execute(action.tool_name, action.args)
            memory.append({"step": step, "result": result})  # 执行结果存入短期记忆

        elif action.type == "final_answer":
            return action.content  # LLM 判断任务完成，返回最终答案
```

可以总结为三个核心模块：
1. 规划
2. 决策
3. 执行

先自下而上讲解：agent 如何实现执行的操作

--- page 5 ---

执行原理: Function Calling

一个完整的带 function calling 的请求:

```json
{
  "model": "deepseek-chat",
  "messages": [
    {
      "role": "user",
      "content": "当前目录下有哪些文件？"
    }
  ],
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "bash",
        "description": "Run a shell command.",
        "strict": true,
        "parameters": {
          "type": "object",
          "properties": {
            "command": {
              "type": "string",
              "description": "shell command to execute"
            },
            "timeout": {
              "type": "number",
              "description": "Command timeout, defaults to 30 second"
            },
            "working_dir": {
              "type": "string",
              "description": "working directory, defaults to current working directory"
            }
          },
          "required": [
            "command"
          ],
          "additionalProperties": false
        }
      }
    }
  ],
  "tool_choice": "auto",
  "temperature": 0.7,
  "max_tokens": 1024,
  "stream": false
}
```

每个对话的 session 中，给发送请求的 Tools 字段填写上你能提供的tools的定义，大模型在理解你的意图之后，会按照你的 "tools" 字段中的定义的格式生成一个回复


1. 多轮对话原理：每次都发送完整上下文，全量发送
https://api-docs.deepseek.com/zh-cn/guides/multi_round_chat

Minimax：同样无状态全量发送
https://platform.minimax.io/docs/api-reference/text-anthropic-api

2. 模型提供商的 "无状态" 对话解决方案：磁盘缓存
https://api-docs.deepseek.com/zh-cn/guides/kv_cache

2.1 少数提供商的 "有状态" 对话解决方案：对话id

Google:
https://ai.google.dev/gemini-api/docs/interactions?hl=zh-cn&ua=chat#server-side-state
https://ai.google.dev/gemini-api/docs/interactions?hl=zh-cn&ua=chat#stateful-conversation

Openai: Assistants API 
https://developers.openai.com/cookbook/examples/assistants_api_overview_python#chat-completions-api-vs-assistants-api

3. 实现代码编写，内容搜索等等功能的底层原理：函数调用
https://api-docs.deepseek.com/zh-cn/guides/tool_calls


现在已经实现了多轮对话了，那么市面上说的 agent 是什么呢？如何实现呢？



上面是一个典型的 Agent 运行流程图，分为

