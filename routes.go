package ai

import (
	"github.com/gofiber/fiber/v3"
	"github.com/nicolasbonnici/gorest/logger"
	"github.com/nicolasbonnici/gorest/rbac"
	"github.com/nicolasbonnici/gorest/response"
	"github.com/nicolasbonnici/gorest/router"
)

const translatePath = "/ai/translate/:resource/:resource_id"

func setupRoutes(r fiber.Router, p *AIPlugin) {
	router.Mount(r.Post, translatePath, rbac.WriteChain(p.db, p.config.chains()), func(c fiber.Ctx) error {
		if p.autoTranslator == nil {
			logger.Log.Warn("AI translate called but auto translation is not configured: set a locale provider and enable auto_translate")
			return response.SendError(c, fiber.StatusServiceUnavailable, "")
		}

		resourceType := c.Params("resource")
		resourceID := c.Params("resource_id")

		result, err := p.autoTranslator.Translate(c.Context(), resourceType, resourceID, nil)
		if err != nil {
			logger.Log.Error("AI translation failed", "resource", resourceType, "resource_id", resourceID, "error", err)
			return response.SendError(c, fiber.StatusInternalServerError, "translation failed")
		}

		return c.JSON(result)
	})
}
