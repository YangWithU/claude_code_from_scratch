package main

import "fmt"

// ChatSession 聊天会话
type ChatSession struct {
	client   *ChatClient
	messages []Message
}

func NewChatSession(client *ChatClient, systemPrompt string) *ChatSession {
	session := &ChatSession{
		client:   client,
		messages: []Message{},
	}

	// 如果提供了系统提示，添加到消息列表
	if systemPrompt != "" {
		session.messages = append(session.messages, Message{
			Role:    "system",
			Content: systemPrompt,
		})
	}

	return session
}

func (s *ChatSession) Send(userMessage string) (string, error) {
	s.messages = append(s.messages, Message{
		Role:    "user",
		Content: userMessage,
	})

	response, err := s.client.SendChatCompletion(s.messages)
	if err != nil {
		return "", err
	}

	s.messages = append(s.messages, Message{
		Role:    "assistant",
		Content: response,
	})

	// fmt.Printf("--- [%v] ---\n", s.messages)

	return response, nil
}

func (s *ChatSession) GetHistory() []Message {
	return s.messages
}

func (s *ChatSession) ClearHistory() {
	if len(s.messages) > 0 && s.messages[0].Role == "system" {
		s.messages = s.messages[:1]
	} else {
		s.messages = []Message{}
	}
}

func example() {
	client := NewChatClient(APIKEY)
	session := NewChatSession(client, "You are a helpful assistant.")

	userMessages := []string{
		"你好，我叫yang",
		"你能记住我的名字吗？",
		"我刚才告诉你我叫什么名字？",
	}

	for _, msg := range userMessages {
		response, err := session.Send(msg)
		if err != nil {
			fmt.Printf("fail to send message: %v\n", err)
			continue
		}
		fmt.Printf("GPT reply: %s\n", response)
	}
}

func SendMessage(content string) {
	response, err := Session.Send(content)
	if err != nil {
		fmt.Printf("fail to send message: %v\n", err)
	}
	fmt.Printf("-> %s\n", response)
}
