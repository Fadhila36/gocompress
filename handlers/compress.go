package handlers

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"gocompress/services"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type CompressHandler struct {
	JobManager *services.JobManager
	TempDir    string
}

func NewCompressHandler(jobManager *services.JobManager, tempDir string) *CompressHandler {
	return &CompressHandler{
		JobManager: jobManager,
		TempDir:    tempDir,
	}
}

// HandleCompress processes the compression request
func (h *CompressHandler) HandleCompress(c *fiber.Ctx) error {
	webhookURL := c.FormValue("webhook_url")
	if webhookURL == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "webhook_url is required"})
	}

	fileCtx, err := c.FormFile("file")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "File upload required"})
	}

	// Mime Check
	src, _ := fileCtx.Open()
	defer src.Close()
	buffer := make([]byte, 512)
	src.Read(buffer)
	mimeType := http.DetectContentType(buffer)
	if !strings.HasPrefix(mimeType, "video/") && !strings.HasPrefix(mimeType, "image/") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid file type"})
	}

	if err := os.MkdirAll(h.TempDir, 0755); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to create temp directory"})
	}

	jobID := uuid.New().String()
	ext := filepath.Ext(fileCtx.Filename)
	tempFilename := fmt.Sprintf("%s%s", jobID, ext)
	tempFilePath := filepath.Join(h.TempDir, tempFilename)

	if err := c.SaveFile(fileCtx, tempFilePath); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to save file"})
	}

	// Enqueue Job via Redis
	payload := services.JobPayload{
		JobID:        jobID,
		OriginalPath: tempFilePath,
		WebhookURL:   webhookURL,
	}

	if err := h.JobManager.EnqueueJob(payload); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to queue job"})
	}

	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"status": "queued",
		"job_id": jobID,
	})
}
