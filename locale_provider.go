package ai

import (
	"context"

	"github.com/google/uuid"
)

type LocaleProvider interface {
	DefaultLocale() string
	TargetLocales() []string
}

// TranslationStore is what the auto-translator reads sources from and writes
// translations to. The gorest-translatable plugin implements it; the ai
// plugin receives it as its declared "translatable" dependency, so translated
// content goes through that plugin instead of into its table directly.
type TranslationStore interface {
	LocaleProvider
	SourceContent(ctx context.Context, resourceType string, resourceID uuid.UUID, locale string) (string, error)
	UpsertContent(ctx context.Context, resourceType string, resourceID uuid.UUID, locale, content string, userID *uuid.UUID) error
}
