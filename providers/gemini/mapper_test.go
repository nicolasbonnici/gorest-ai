package gemini

import (
	"testing"

	"github.com/nicolasbonnici/gorest-ai/providers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapChatRequest_RolesAndSystemInstruction(t *testing.T) {
	got := mapChatRequest(&providers.ChatRequest{
		MaxTokens: 50, Temperature: 0.5,
		Messages: []providers.Message{
			{Role: "system", Content: "translate to fr"},
			{Role: "user", Content: "hello"},
			{Role: "assistant", Content: "bonjour"},
		},
	})

	require.NotNil(t, got.SystemInstruction, "system messages must reach Gemini")
	assert.Equal(t, []GeminiPart{{Text: "translate to fr"}}, got.SystemInstruction.Parts)
	assert.Equal(t, []GeminiContent{
		{Role: "user", Parts: []GeminiPart{{Text: "hello"}}},
		{Role: "model", Parts: []GeminiPart{{Text: "bonjour"}}},
	}, got.Contents)
	assert.Equal(t, 50, got.GenerationConfig.MaxOutputTokens)
	assert.InDelta(t, 0.5, got.GenerationConfig.Temperature, 1e-9)
}

func TestMapChatRequest_NoSystemMessageOmitsInstruction(t *testing.T) {
	got := mapChatRequest(&providers.ChatRequest{Messages: []providers.Message{{Role: "user", Content: "hi"}}})
	assert.Nil(t, got.SystemInstruction)
}

func TestMapChatResponse(t *testing.T) {
	got := mapChatResponse(&GeminiResponse{
		Candidates: []GeminiCandidate{{
			Content:      GeminiContent{Parts: []GeminiPart{{Text: "Bon"}, {Text: "jour"}}},
			FinishReason: "STOP",
		}},
		UsageMetadata: &GeminiUsageMetadata{PromptTokenCount: 4, CandidatesTokenCount: 2, TotalTokenCount: 6},
	}, "gemini-pro")

	assert.Equal(t, &providers.ChatResponse{
		Content: "Bonjour", Model: "gemini-pro",
		PromptTokens: 4, CompletionTokens: 2, TotalTokens: 6, FinishReason: "STOP",
	}, got)
}

func TestMapChatResponse_NoCandidatesOrUsage(t *testing.T) {
	assert.Equal(t, &providers.ChatResponse{Model: "m"}, mapChatResponse(&GeminiResponse{}, "m"))

	got := mapChatResponse(&GeminiResponse{Candidates: []GeminiCandidate{{Content: GeminiContent{Parts: []GeminiPart{{Text: "x"}}}}}}, "m")
	assert.Equal(t, 0, got.TotalTokens, "missing usage metadata reads as zero, not a panic")
}
