package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
	"gocompress/handlers"
	"gocompress/services"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"go.uber.org/zap"
)

func main() {
	zapLogger, err := zap.NewProduction()
	if err != nil {
		log.Fatalf("can't initialize zap logger: %v", err)
	}
	defer zapLogger.Sync()

	// Configuration
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}
	apiSecret := os.Getenv("API_SECRET")
	outputDir := "./output"
	tempDir := "./temp"
	maxWorkers := 5

	// Services
	s3Uploader, err := services.NewS3Uploader()
	if err != nil {
		zapLogger.Fatal("Failed to initialize S3 Uploader", zap.Error(err))
	}

	jobManager := services.NewJobManager(redisAddr, zapLogger)
	defer jobManager.Shutdown()

	jobProcessor := services.NewJobProcessor(redisAddr, maxWorkers, outputDir, zapLogger, s3Uploader)

	// Fiber App
	app := fiber.New(fiber.Config{
		BodyLimit: 500 * 1024 * 1024,
	})
	app.Use(logger.New())
	app.Use(cors.New(cors.Config{AllowOrigins: "*"}))
	app.Use(limiter.New(limiter.Config{Max: 20, Expiration: 1 * time.Minute}))

	compressHandler := handlers.NewCompressHandler(jobManager, tempDir)

	api := app.Group("/api")
	api.Use(func(c *fiber.Ctx) error {
		if c.Get("X-Secret-Key") != apiSecret {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
		}
		return c.Next()
	})
	api.Post("/compress", compressHandler.HandleCompress)

	// Run Asynq Server in Goroutine
	go func() {
		if err := jobProcessor.Start(); err != nil {
			zapLogger.Fatal("Failed to start Asynq worker", zap.Error(err))
		}
	}()

	// Run Fiber App in Goroutine
	go func() {
		if err := app.Listen(":" + port); err != nil {
			zapLogger.Fatal("Failed to start server", zap.Error(err))
		}
	}()

	// Graceful Shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	zapLogger.Info("Shutting down...")
	jobProcessor.Shutdown()
	app.Shutdown()
	zapLogger.Info("Exited")
}
