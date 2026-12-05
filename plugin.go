package ai

import (
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/nicolasbonnici/gorest/database"
	"github.com/nicolasbonnici/gorest/logger"
	"github.com/nicolasbonnici/gorest/plugin"

	"github.com/nicolasbonnici/gorest-ai/migrations"
	"github.com/nicolasbonnici/gorest-ai/providers"
	"github.com/nicolasbonnici/gorest-ai/providers/anthropic"
	"github.com/nicolasbonnici/gorest-ai/providers/gemini"
	"github.com/nicolasbonnici/gorest-ai/providers/mistral"
	"github.com/nicolasbonnici/gorest-ai/providers/openai"
)

const (
	modulePath             = "github.com/nicolasbonnici/gorest-ai"
	translatableDependency = "translatable"
)

var (
	_ plugin.Plugin            = (*AIPlugin)(nil)
	_ plugin.EndpointSetup     = (*AIPlugin)(nil)
	_ plugin.ManifestProvider  = (*AIPlugin)(nil)
	_ plugin.MigrationProvider = (*AIPlugin)(nil)
)

type AIPlugin struct {
	config         Config
	db             database.Database
	registry       *providers.ProviderRegistry
	service        *Service
	store          TranslationStore
	autoTranslator *AutoTranslator
}

func NewPlugin() plugin.Plugin {
	return &AIPlugin{
		registry: providers.NewProviderRegistry(),
	}
}

func (p *AIPlugin) Name() string {
	return "ai"
}

func (p *AIPlugin) Manifest() plugin.Manifest {
	return plugin.Manifest{
		Version: plugin.ModuleVersion(modulePath),
		GoREST:  ">=0.8.0 <0.9.0",
		// Translations are read and written through gorest-translatable.
		Dependencies: []string{translatableDependency},
		WriteRoutes: []plugin.Route{
			{Method: fiber.MethodPost, Path: translatePath},
		},
	}
}

func (p *AIPlugin) Initialize(raw map[string]any) error {
	cfg, env, err := plugin.DecodeConfig[Config](raw)
	if err != nil {
		return err
	}
	if env.DB == nil {
		return fmt.Errorf("database connection is required")
	}
	cfg.Database = env.DB
	cfg.AuthMiddleware = env.AuthMiddleware()
	p.config, p.db = *cfg, env.DB

	if err := p.initializeProviders(); err != nil {
		return fmt.Errorf("failed to initialize providers: %w", err)
	}

	p.service = NewService(&p.config, p.registry, p.db)

	if store, ok := env.Deps[translatableDependency].(TranslationStore); ok {
		p.SetTranslationStore(store)
	} else if p.config.AutoTranslate {
		return fmt.Errorf("auto_translate needs the %q plugin to provide a translation store", translatableDependency)
	}

	logger.Log.Info("AI plugin initialized",
		"default_provider", p.config.DefaultProvider,
		"enabled_providers", p.config.EnabledProviders,
		"cache_enabled", p.config.EnableCache,
		"quota_enabled", p.config.EnableQuota,
	)

	return nil
}

// SetTranslationStore replaces the store the auto-translator uses. Initialize
// already wires the "translatable" dependency; this exists for hosts that
// supply their own store.
func (p *AIPlugin) SetTranslationStore(store TranslationStore) {
	p.store = store
	if p.config.AutoTranslate && p.service != nil && store != nil {
		p.autoTranslator = NewAutoTranslator(p.service, p.db, store, &p.config)
	}
}

// SetLocaleProvider is kept for hosts written against v0.7, which passed the
// translatable service here. A provider that is also a TranslationStore
// becomes the store; anything else is ignored, because translations can no
// longer be written behind the translatable plugin's back.
//
// Deprecated: Initialize wires the translatable dependency itself.
func (p *AIPlugin) SetLocaleProvider(lp LocaleProvider) {
	if store, ok := lp.(TranslationStore); ok {
		p.SetTranslationStore(store)
	}
}

func (p *AIPlugin) GetAutoTranslator() *AutoTranslator {
	return p.autoTranslator
}

func (p *AIPlugin) initializeProviders() error {
	for _, name := range p.config.EnabledProviders {
		apiKey := p.config.GetProviderAPIKey(name)
		baseURL := p.config.GetProviderBaseURL(name)

		var provider providers.Provider
		switch name {
		case "anthropic":
			provider = anthropic.NewClient(apiKey, baseURL)
		case "openai":
			provider = openai.NewClient(apiKey, baseURL)
		case "gemini":
			provider = gemini.NewClient(apiKey, baseURL)
		case "mistral":
			provider = mistral.NewClient(apiKey, baseURL)
		default:
			continue
		}

		if err := p.registry.Register(provider); err != nil {
			return fmt.Errorf("failed to register provider %s: %w", name, err)
		}
	}

	logger.Log.Info("providers registered", "count", len(p.config.EnabledProviders))
	return nil
}

func (p *AIPlugin) MigrationSource() any {
	return migrations.NewSource()
}

func (p *AIPlugin) MigrationDependencies() []string {
	return nil
}

func (p *AIPlugin) SetupEndpoints(router fiber.Router) error {
	setupRoutes(router, p)
	return nil
}

func (p *AIPlugin) GetService() *Service {
	return p.service
}

func (p *AIPlugin) GetRegistry() *providers.ProviderRegistry {
	return p.registry
}
