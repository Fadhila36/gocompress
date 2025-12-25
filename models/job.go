package models

import "time"

// JobStatus defines the status of a compression job
type JobStatus string

const (
	StatusQueued  JobStatus = "queued"
	StatusProcessing JobStatus = "processing"
	StatusSuccess JobStatus = "success"
	StatusFailed  JobStatus = "failed"
)

// Job represents a background compression task
type Job struct {
	ID           string    `json:"job_id"`
	OriginalPath string    `json:"-"`
	OutputPath   string    `json:"download_url,omitempty"`
	WebhookURL   string    `json:"-"`
	Status       JobStatus `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	CompletedAt  time.Time `json:"completed_at,omitempty"`
	ErrorMessage string    `json:"error,omitempty"`
}

// CompressionRequest represents the payload for the compression endpoint (when using JSON)
// Even for multipart, we might extract webhook_url from form fields.
type CompressionRequest struct {
	WebhookURL string `json:"webhook_url" form:"webhook_url"`
	FileURL    string `json:"file_url,omitempty"` // Optional: if downloading from URL
}

// WebhookPayload represents the data sent to the webhook upon completion
type WebhookPayload struct {
	JobID          string `json:"job_id"`
	Status         string `json:"status"`
	DownloadURL    string `json:"download_url"`
	OriginalSize   int64  `json:"original_size"`
	CompressedSize int64  `json:"compressed_size"`
	Error          string `json:"error,omitempty"`
}
