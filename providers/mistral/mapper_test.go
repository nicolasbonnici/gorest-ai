package mistral

import (
	"testing"

	"github.com/nicolasbonnici/gorest-ai/providers"
	"github.com/stretchr/testify/assert"
)

func TestMapChatRequest_KeepsRolesAndOrder(t *testing.T) {
	got := mapChatRequest(&providers.ChatRequest{
		Model: "m", MaxTokens: 10, Temperature: 0.1, Stream: true,
		Messages: []providers.Message{
			{Role: "system", Content: "s"},
			{Role: "user", Content: "u"},
			{Role: "assistant", Content: "a"},
		},
	})

	assert.Equal(t, []MistralMessage{{Role: "system", Content: "s"}, {Role: "user", Content: "u"}, {Role: "assistant", Content: "a"}}, got.Messages)
	assert.Equal(t, "m", got.Model)
	assert.Equal(t, 10, got.MaxTokens)
	assert.InDelta(t, 0.1, got.Temperature, 1e-9)
	assert.True(t, got.Stream)
}

func TestMapChatResponse_FirstChoice(t *testing.T) {
	got := mapChatResponse(&MistralResponse{
		ID: "id", Model: "m",
		Choices: []MistralChoice{
			{Message: MistralMessage{Role: "assistant", Content: "first"}, FinishReason: "stop"},
			{Message: MistralMessage{Role: "assistant", Content: "second"}},
		},
		Usage: MistralUsage{PromptTokens: 3, CompletionTokens: 2, TotalTokens: 5},
	})

	assert.Equal(t, &providers.ChatResponse{
		ID: "id", Content: "first", Model: "m",
		PromptTokens: 3, CompletionTokens: 2, TotalTokens: 5, FinishReason: "stop",
	}, got)
}

func TestMapChatResponse_NoChoices(t *testing.T) {
	assert.Equal(t, &providers.ChatResponse{ID: "id", Model: "m"}, mapChatResponse(&MistralResponse{ID: "id", Model: "m"}))
}
