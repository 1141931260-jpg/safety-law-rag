package api

import (
	"database/sql"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"

	"safety-law-rag/backend/internal/graph"
)

type GraphHandler struct {
	Service *graph.Service
}

func NewGraphHandler(svc *graph.Service) *GraphHandler {
	return &GraphHandler{Service: svc}
}

func (h *GraphHandler) Get(c *fiber.Ctx) error {
	docID := c.Query("document_id")
	query := c.Query("q")
	limit, _ := strconv.Atoi(c.Query("limit", "130"))
	res, err := h.Service.GetGraph(c.UserContext(), docID, query, limit)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "document not found")
		}
		return err
	}
	return c.JSON(res)
}

func (h *GraphHandler) Extract(c *fiber.Ctx) error {
	docID := c.Params("id")
	if docID == "" {
		return fiber.NewError(fiber.StatusBadRequest, "document id is required")
	}
	res, err := h.Service.ExtractDocumentWithAI(c.UserContext(), docID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, "document not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(res)
}

func (h *GraphHandler) Reset(c *fiber.Ctx) error {
	docID := c.Params("id")
	if docID == "" {
		return fiber.NewError(fiber.StatusBadRequest, "document id is required")
	}
	if err := h.Service.DeleteDocumentGraph(docID); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"document_id": docID, "reset": true})
}
