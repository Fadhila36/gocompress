package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"github.com/hibiken/asynq"
	"go.uber.org/zap"
)

const (
	TypeCompressMedia = "media:compress"
)

// JobPayload defines data for the task
type JobPayload struct {
	JobID        string
	OriginalPath string
	WebhookURL   string
}

// JobManager handles enqueuing jobs (Client)
type JobManager struct {
	Client *asynq.Client
	Logger *zap.Logger
}

func NewJobManager(redisAddr string, logger *zap.Logger) *JobManager {
	client := asynq.NewClient(asynq.RedisClientOpt{Addr: redisAddr})
	return &JobManager{
		Client: client,
		Logger: logger,
	}
}

func (jm *JobManager) EnqueueJob(payload JobPayload) error {
	jsonPayload, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	task := asynq.NewTask(TypeCompressMedia, jsonPayload)
	
	// Enqueue task
	info, err := jm.Client.Enqueue(task)
	if err != nil {
		jm.Logger.Error("Failed to enqueue task", zap.Error(err))
		return err
	}
	jm.Logger.Info("Enqueued task", zap.String("task_id", info.ID), zap.String("queue", info.Queue))
	return nil
}

func (jm *JobManager) Shutdown() {
	jm.Client.Close()
}

// JobProcessor handles processing jobs (Worker Server)
type JobProcessor struct {
	Server     *asynq.Server
	Logger     *zap.Logger
	S3Uploader *S3Uploader
	OutputDir  string
}

func NewJobProcessor(redisAddr string, concurrency int, outputDir string, logger *zap.Logger, s3Uploader *S3Uploader) *JobProcessor {
	srv := asynq.NewServer(
		asynq.RedisClientOpt{Addr: redisAddr},
		asynq.Config{
			Concurrency: concurrency,
			Queues: map[string]int{
				"default": 1,
			},
			Logger: logger.Sugar(),
			ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, task *asynq.Task, err error) {
				logger.Error("Task processing failed", zap.String("type", task.Type()), zap.Error(err))
			}),
		},
	)

	return &JobProcessor{
		Server:     srv,
		Logger:     logger,
		S3Uploader: s3Uploader,
		OutputDir:  outputDir,
	}
}

// Start runs the worker server
func (jp *JobProcessor) Start() error {
	mux := asynq.NewServeMux()
	mux.HandleFunc(TypeCompressMedia, jp.ProcessTask)

	jp.Logger.Info("Starting Asynq Worker Server...")
	return jp.Server.Run(mux)
}

func (jp *JobProcessor) Shutdown() {
	jp.Server.Shutdown()
}

// ProcessTask is the handler function for Asynq
func (jp *JobProcessor) ProcessTask(ctx context.Context, t *asynq.Task) error {
	var p JobPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("json.Unmarshal failed: %v: %w", err, asynq.SkipRetry)
	}

	logger := jp.Logger.With(zap.String("job_id", p.JobID))
	logger.Info("Processing task", zap.String("original_path", p.OriginalPath))

	start := time.Now()

	// Compress
	result, err := CompressMedia(ctx, p.OriginalPath, jp.OutputDir, logger)
	
	webhookPayload := map[string]interface{}{
		"job_id": p.JobID,
		"status": "failed",
	}

	if err != nil {
		webhookPayload["error"] = err.Error()
		// If fails, we return err so Asynq can retry. 
		return fmt.Errorf("compression failed: %w", err)
	}

	// Success
	duration := time.Since(start)
	logger.Info("Compression finished", zap.Duration("duration", duration))
	
	// Upload to S3
	s3Key := result.OutputPath
	_, uploadErr := jp.S3Uploader.UploadFile(filepath.Join(jp.OutputDir, result.OutputPath), s3Key)
	
	if uploadErr != nil {
		return fmt.Errorf("s3 upload failed: %w", uploadErr)
	}

	// Generate Presigned URL
	presignedURL, signErr := jp.S3Uploader.GeneratePresignedURL(s3Key)
	if signErr != nil {
		return fmt.Errorf("presign failed: %w", signErr)
	}

	// Cleanup
	ScheduleCleanup(filepath.Join(jp.OutputDir, result.OutputPath), 1*time.Second)
	ScheduleCleanup(p.OriginalPath, 1*time.Second) 

	// Send Webhook
	webhookPayload["status"] = "success"
	webhookPayload["download_url"] = presignedURL
	webhookPayload["original_size"] = result.OriginalSize
	webhookPayload["compressed_size"] = result.CompressedSize
	
	if p.WebhookURL != "" {
		sendWebhook(p.WebhookURL, webhookPayload, logger)
	}

	return nil
}

func sendWebhook(url string, payload interface{}, logger *zap.Logger) {
	jsonData, _ := json.Marshal(payload)
	maxRetries := 3
	backoff := []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second}

	for i := 0; i <= maxRetries; i++ {
		// Use http.Post here
		resp, err := http.Post(url, "application/json", bytes.NewBuffer(jsonData))
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode < 400 {
				logger.Info("Webhook sent successfully")
				return
			}
		}
		if i < maxRetries {
			time.Sleep(backoff[i])
		}
	}
	logger.Error("Failed to send webhook after retries")
}
