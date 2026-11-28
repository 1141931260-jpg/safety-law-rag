package api

import (
	"bufio"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"safety-law-rag/backend/internal/audit"
	"safety-law-rag/backend/internal/sse"
)

type AuditHandler struct {
	Audit     *audit.Service
	UploadDir string
}

func NewAuditHandler(auditService *audit.Service, uploadDir string) *AuditHandler {
	return &AuditHandler{Audit: auditService, UploadDir: uploadDir}
}

func (h *AuditHandler) ListChecklists(c *fiber.Ctx) error {
	items, err := h.Audit.ListChecklists()
	if err != nil {
		return err
	}
	return c.JSON(items)
}

func (h *AuditHandler) CreateJob(c *fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return fiber.NewError(400, "SOP file is required")
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(fh.Filename), "."))
	if ext != "docx" && ext != "pdf" && ext != "txt" && ext != "md" {
		return fiber.NewError(400, "only docx/pdf/txt/md SOP files are supported")
	}

	filename := uuid.NewString() + "_sop_" + filepath.Base(fh.Filename)
	savePath := filepath.Join(h.UploadDir, filename)
	if err := c.SaveFile(fh, savePath); err != nil {
		return err
	}

	standardCode := strings.TrimSpace(c.FormValue("standard_code"))
	category := strings.TrimSpace(c.FormValue("category"))

	job, err := h.Audit.CreateJob(fh.Filename, savePath, ext, standardCode, category)
	if err != nil {
		return fiber.NewError(400, err.Error())
	}
	return c.JSON(job)
}

func (h *AuditHandler) ListJobs(c *fiber.Ctx) error {
	jobs, err := h.Audit.ListJobs()
	if err != nil {
		return err
	}
	return c.JSON(jobs)
}

func (h *AuditHandler) GetJob(c *fiber.Ctx) error {
	job, findings, err := h.Audit.GetJobDetail(c.Params("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fiber.NewError(404, "audit job not found")
		}
		return err
	}
	return c.JSON(fiber.Map{
		"job":      job,
		"findings": findings,
	})
}

func (h *AuditHandler) DeleteJob(c *fiber.Ctx) error {
	id := c.Params("id")
	if err := h.Audit.DeleteJob(id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fiber.NewError(404, "audit job not found")
		}
		return err
	}
	return c.JSON(fiber.Map{"id": id, "deleted": true})
}

func (h *AuditHandler) StreamJob(c *fiber.Ctx) error {
	jobID := c.Params("id")
	job, snapshot, liveCh, unsub, err := h.Audit.Subscribe(jobID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fiber.NewError(404, "audit job not found")
		}
		return err
	}

	c.Set("Content-Type", "text/event-stream; charset=utf-8")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")

	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		defer unsub()

		seen := make(map[string]bool, len(snapshot))
		if err := sse.WriteEvent(w, "progress", map[string]int{
			"completed": len(snapshot),
			"total":     job.TotalRules,
		}); err != nil {
			return
		}
		for _, f := range snapshot {
			seen[f.RuleID] = true
			if err := sse.WriteEvent(w, "finding", f); err != nil {
				return
			}
		}

		// Already terminal job: send summary + done immediately.
		if liveCh == nil {
			if job.Status == audit.JobFailed {
				_ = sse.WriteEvent(w, "app_error", map[string]string{"error": job.ErrorMessage})
				return
			}
			_ = sse.WriteEvent(w, "summary", job)
			_ = sse.WriteEvent(w, "done", map[string]bool{"done": true})
			return
		}

		for ev := range liveCh {
			if ev.Type == "finding" {
				if f, ok := ev.Data.(audit.AuditFinding); ok {
					if seen[f.RuleID] {
						continue
					}
					seen[f.RuleID] = true
				}
			}
			if err := sse.WriteEvent(w, ev.Type, ev.Data); err != nil {
				return
			}
		}
	})
	return nil
}

func (h *AuditHandler) UpdateFindingReview(c *fiber.Ctx) error {
	var req struct {
		ReviewStatus string `json:"review_status"`
		ReviewNote   string `json:"review_note"`
	}
	if err := c.BodyParser(&req); err != nil {
		return err
	}
	updated, err := h.Audit.UpdateFindingReview(c.Params("id"), req.ReviewStatus, req.ReviewNote)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fiber.NewError(404, "audit finding not found")
		}
		return fiber.NewError(400, err.Error())
	}
	return c.JSON(updated)
}

func (h *AuditHandler) ExportJob(c *fiber.Ctx) error {
	job, findings, err := h.Audit.GetJobDetail(c.Params("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fiber.NewError(404, "audit job not found")
		}
		return err
	}
	data, err := audit.ExportXLSX(job, findings)
	if err != nil {
		return err
	}

	baseName := strings.TrimSuffix(job.Filename, filepath.Ext(job.Filename))
	if baseName == "" {
		baseName = "sop-audit"
	}
	outName := fmt.Sprintf("%s_合规差距自查报告.xlsx", baseName)
	c.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"audit_report.xlsx\"; filename*=UTF-8''%s", url.PathEscape(outName)))
	return c.Send(data)
}
