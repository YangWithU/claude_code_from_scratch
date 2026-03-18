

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

