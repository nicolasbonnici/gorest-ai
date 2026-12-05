package anthropic

import (
	"testing"

	"github.com/nicolasbonnici/gorest-ai/providers"
	"github.com/stretchr/testify/assert"
)

func TestMapChatRequest_SystemMessagesMoveToSystemField(t *testing.T) {
	got := mapChatRequest(&providers.ChatRequest{
		Model: "claude", MaxTokens: 100, Temperature: 0.2, Stream: true,
		Messages: []providers.Message{
			{Role: "system", Content: "be brief"},
			{Role: "user", Content: "hi"},
			{Role: "system", Content: "answer in JSON"},
			{Role: "assistant", Content: "hello"},
		},
	})

	assert.Equal(t, "be brief\n\nanswer in JSON", got.System)
	assert.Equal(t, []AnthropicMessage{{Role: "user", Content: "hi"}, {Role: "assistant", Content: "hello"}}, got.Messages)
	assert.Equal(t, "claude", got.Model)
	assert.Equal(t, 100, got.MaxTokens)
	assert.InDelta(t, 0.2, got.Temperature, 1e-9)
	assert.True(t, got.Stream)
}

func TestMapChatRequest_NoMessagesEncodesAnEmptyList(t *testing.T) {
	got := mapChatRequest(&providers.ChatRequest{})
	assert.NotNil(t, got.Messages, "the API rejects a null messages field")
	assert.Empty(t, got.System)
}

func TestMapChatResponse_JoinsTextBlocksAndSumsUsage(t *testing.T) {
	got := mapChatResponse(&AnthropicResponse{
		ID: "msg_1", Model: "claude", StopReason: "end_turn",
		Content: []AnthropicContent{{Type: "text", Text: "Hel"}, {Type: "tool_use", Text: "ignored"}, {Type: "text", Text: "lo"}},
		Usage:   AnthropicUsage{InputTokens: 7, OutputTokens: 3},
	})

	assert.Equal(t, &providers.ChatResponse{
		ID: "msg_1", Content: "Hello", Model: "claude",
		PromptTokens: 7, CompletionTokens: 3, TotalTokens: 10, FinishReason: "end_turn",
	}, got)
}
