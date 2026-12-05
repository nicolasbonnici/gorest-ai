package ai

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nicolasbonnici/gorest/database"
	"github.com/nicolasbonnici/gorest/databasetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- mocks ---

// fakeStore stands in for gorest-translatable.
type fakeStore struct {
	defaultLocale string
	targetLocales []string
	source        string
	sourceErr     error
	upsertErr     error
	upserts       map[string]string
}

func newStore(source string, targets ...string) *fakeStore {
	return &fakeStore{defaultLocale: "en", targetLocales: targets, source: source, upserts: map[string]string{}}
}

func (s *fakeStore) DefaultLocale() string   { return s.defaultLocale }
func (s *fakeStore) TargetLocales() []string { return s.targetLocales }
func (s *fakeStore) SourceContent(context.Context, string, uuid.UUID, string) (string, error) {
	if s.sourceErr != nil {
		return "", s.sourceErr
	}
	return s.source, nil
}
func (s *fakeStore) UpsertContent(_ context.Context, _ string, _ uuid.UUID, locale, content string, _ *uuid.UUID) error {
	if s.upsertErr != nil {
		return s.upsertErr
	}
	s.upserts[locale] = content
	return nil
}

// logDB answers the ai_translation_log lookups with hash for every locale, or
// with no row when hash is empty.
func logDB(hash string) *databasetest.Fake {
	return &databasetest.Fake{QueryRowFunc: func(context.Context, string, []any) database.Row {
		if hash == "" {
			return databasetest.ErrRow(sql.ErrNoRows)
		}
		return databasetest.NewRow(hash)
	}}
}

type mockChatter struct {
	response *ChatResponseDTO
	err      error
	calls    int
}

func (m *mockChatter) Chat(_ context.Context, _ *ChatRequestDTO, _ *uuid.UUID) (*ChatResponseDTO, error) {
	m.calls++
	return m.response, m.err
}

// --- tests ---

func TestSha256Hash(t *testing.T) {
	h := sha256Hash("hello")
	assert.Len(t, h, 64)
	assert.Equal(t, sha256Hash("hello"), sha256Hash("hello"))
	assert.NotEqual(t, sha256Hash("hello"), sha256Hash("world"))
}

func TestExtractJSON(t *testing.T) {
	plain := `{"a":"b"}`
	assert.Equal(t, plain, extractJSON(plain))

	wrapped := "```json\n{\"a\":\"b\"}\n```"
	assert.Equal(t, `{"a":"b"}`, extractJSON(wrapped))

	wrappedNoLang := "```\n{\"a\":\"b\"}\n```"
	assert.Equal(t, `{"a":"b"}`, extractJSON(wrappedNoLang))
}

func TestAutoTranslator_IsAllowed(t *testing.T) {
	cfg := &Config{}
	at := NewAutoTranslator(nil, nil, nil, cfg)

	assert.True(t, at.isAllowed("post"), "empty allowed list means all allowed")
	assert.True(t, at.isAllowed("comment"))

	cfg.AllowedResourceTypes = []string{"post"}
	assert.True(t, at.isAllowed("post"))
	assert.False(t, at.isAllowed("comment"))
}

func TestAutoTranslator_Translate_TypeNotAllowed(t *testing.T) {
	at := NewAutoTranslator(nil, nil, newStore("", "fr"), &Config{
		AllowedResourceTypes: []string{"post"},
	})
	result, err := at.Translate(context.Background(), "comment", uuid.New().String(), nil)
	require.NoError(t, err)
	assert.Empty(t, result.Translated)
	assert.Empty(t, result.Skipped)
	assert.Empty(t, result.Failed)
}

func TestAutoTranslator_Translate_NoTargetLocales(t *testing.T) {
	at := NewAutoTranslator(nil, nil, newStore(""), &Config{})
	result, err := at.Translate(context.Background(), "post", uuid.New().String(), nil)
	require.NoError(t, err)
	assert.Empty(t, result.Translated)
}

func TestAutoTranslator_Translate_SourceNotFound(t *testing.T) {
	store := newStore("", "fr")
	store.sourceErr = sql.ErrNoRows
	at := NewAutoTranslator(nil, logDB(""), store, &Config{})
	_, err := at.Translate(context.Background(), "post", uuid.New().String(), nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "source translation not found")
}

func TestAutoTranslator_Translate_InvalidID(t *testing.T) {
	at := NewAutoTranslator(nil, logDB(""), newStore("{}", "fr"), &Config{})
	_, err := at.Translate(context.Background(), "post", "not-a-uuid", nil)
	assert.Error(t, err)
}

func TestAutoTranslator_Translate_AllSkipped(t *testing.T) {
	sourceContent := `{"title":"Hello"}`
	at := NewAutoTranslator(nil, logDB(sha256Hash(sourceContent)), newStore(sourceContent, "fr", "es"), &Config{})
	result, err := at.Translate(context.Background(), "post", uuid.New().String(), nil)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"fr", "es"}, result.Skipped)
	assert.Empty(t, result.Translated)
	assert.Empty(t, result.Failed)
}

func TestAutoTranslator_Translate_BatchSuccess(t *testing.T) {
	store := newStore(`{"title":"Hello"}`, "fr", "es")
	db := logDB("")
	chatter := &mockChatter{
		response: &ChatResponseDTO{
			Content:   `{"fr":{"title":"Bonjour"},"es":{"title":"Hola"}}`,
			CreatedAt: time.Now(),
		},
	}

	at := NewAutoTranslator(chatter, db, store, &Config{})
	result, err := at.Translate(context.Background(), "post", uuid.New().String(), nil)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"fr", "es"}, result.Translated)
	assert.Empty(t, result.Failed)
	assert.Equal(t, 1, chatter.calls)
	assert.JSONEq(t, `{"title":"Bonjour"}`, store.upserts["fr"])

	var logged int
	for _, c := range db.Calls() {
		if c.Method == "Exec" {
			assert.Contains(t, c.Query, "ai_translation_log", "only the plugin's own table is written directly")
			logged++
		}
	}
	assert.Equal(t, 2, logged)
}

func TestAutoTranslator_Translate_BatchFallbackToPerLocale(t *testing.T) {
	callCount := 0
	chatter := &mockChatterFn{
		fn: func(req *ChatRequestDTO) (*ChatResponseDTO, error) {
			callCount++
			if callCount == 1 {
				return nil, errors.New("batch failed")
			}
			return &ChatResponseDTO{Content: `{"title":"translated"}`, CreatedAt: time.Now()}, nil
		},
	}

	at := NewAutoTranslator(chatter, logDB(""), newStore(`{"title":"Hello"}`, "fr", "es"), &Config{})
	result, err := at.Translate(context.Background(), "post", uuid.New().String(), nil)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"fr", "es"}, result.Translated)
	assert.Empty(t, result.Failed)
	assert.Equal(t, 3, callCount)
}

func TestAutoTranslator_Translate_PerLocaleFails(t *testing.T) {
	chatter := &mockChatterFn{
		fn: func(_ *ChatRequestDTO) (*ChatResponseDTO, error) {
			return nil, errors.New("AI unavailable")
		},
	}

	at := NewAutoTranslator(chatter, logDB(""), newStore(`{"title":"Hello"}`, "fr"), &Config{})
	result, err := at.Translate(context.Background(), "post", uuid.New().String(), nil)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"fr"}, result.Failed)
	assert.Empty(t, result.Translated)
}

func TestAutoTranslator_Translate_StoreWriteFails(t *testing.T) {
	store := newStore(`{"title":"Hello"}`, "fr")
	store.upsertErr = errors.New("write refused")
	chatter := &mockChatter{response: &ChatResponseDTO{Content: `{"fr":{"title":"Bonjour"}}`}}

	at := NewAutoTranslator(chatter, logDB(""), store, &Config{})
	result, err := at.Translate(context.Background(), "post", uuid.New().String(), nil)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"fr"}, result.Failed)
}

func TestAutoTranslator_Translate_BatchResponseMissingLocale(t *testing.T) {
	// batch returns a response but missing the requested locale; per-locale fallback also fails
	callCount := 0
	chatter := &mockChatterFn{
		fn: func(_ *ChatRequestDTO) (*ChatResponseDTO, error) {
			callCount++
			if callCount == 1 {
				return &ChatResponseDTO{Content: `{"de":{"title":"Hallo"}}`, CreatedAt: time.Now()}, nil
			}
			return nil, errors.New("per-locale also failed")
		},
	}

	at := NewAutoTranslator(chatter, logDB(""), newStore(`{"title":"Hello"}`, "fr"), &Config{})
	result, err := at.Translate(context.Background(), "post", uuid.New().String(), nil)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"fr"}, result.Failed)
}

func TestAutoTranslator_TranslateAsync_DoesNotBlock(t *testing.T) {
	store := newStore("", "fr")
	store.sourceErr = sql.ErrNoRows
	at := NewAutoTranslator(nil, logDB(""), store, &Config{})
	at.TranslateAsync(context.Background(), "post", uuid.New().String(), nil)
}

// mockChatterFn allows per-call control.
type mockChatterFn struct {
	fn func(*ChatRequestDTO) (*ChatResponseDTO, error)
}

func (m *mockChatterFn) Chat(_ context.Context, req *ChatRequestDTO, _ *uuid.UUID) (*ChatResponseDTO, error) {
	return m.fn(req)
}
