package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/media-pipeline/gateway/handlers"
	"github.com/media-pipeline/gateway/models"
	"github.com/media-pipeline/gateway/services"
)

func main() {
	gatewayPort := getEnv("GATEWAY_PORT", "8080")
	minioEndpoint := getEnv("MINIO_ENDPOINT", "minio:9000")
	minioAccessKey := getEnv("MINIO_ACCESS_KEY", "minioadmin")
	minioSecretKey := getEnv("MINIO_SECRET_KEY", "minioadmin")
	jobTimeoutMinutes := getEnvInt("JOB_TIMEOUT_MINUTES", 30)
	heartbeatTimeoutSeconds := getEnvInt("HEARTBEAT_TIMEOUT_SECONDS", 15)

	minioClient, err := services.NewMinIOClient(minioEndpoint, minioAccessKey, minioSecretKey)
	if err != nil {
		log.Fatalf("Failed to create MinIO client: %v", err)
	}

	ctx := context.Background()
	if err := minioClient.InitializeBuckets(ctx); err != nil {
		log.Printf("Warning: Failed to initialize buckets: %v", err)
	}

	jobQueue := services.NewJobQueue(jobTimeoutMinutes)
	workerPool := services.NewWorkerPool(heartbeatTimeoutSeconds)

	app := fiber.New(fiber.Config{
		ReadTimeout:  300 * time.Second,
		WriteTimeout: 300 * time.Second,
		BodyLimit:    100 * 1024 * 1024, // 100MB max file size
	})

	app.Use(recover.New())
	app.Use(logger.New())
	app.Use(cors.New())

	uploadHandler := handlers.NewUploadHandler(minioClient)
	jobHandler := handlers.NewJobHandler(jobQueue, workerPool, minioClient)

	api := app.Group("/api/v1")

	api.Post("/upload", uploadHandler.UploadVideo)
	api.Post("/upload/:type", uploadHandler.GetPresignedUploadURL)
	api.Post("/subtitles", uploadHandler.UploadSubtitle)
	api.Get("/files/:id", uploadHandler.DownloadFile)
	api.Get("/files/:id/url", uploadHandler.GetPresignedURL)

	api.Post("/jobs", jobHandler.SubmitJob)
	api.Get("/jobs", jobHandler.ListJobs)
	api.Get("/jobs/:id", jobHandler.GetJob)

	api.Post("/workers/register", jobHandler.RegisterWorker)
	api.Post("/workers/:id/heartbeat", jobHandler.WorkerHeartbeat)
	api.Get("/workers", jobHandler.ListWorkers)
	api.Get("/workers/:id", jobHandler.GetWorker)
	api.Post("/workers/:id/disconnect", jobHandler.DisconnectWorker)

	workerAPI := api.Group("/worker")
	workerAPI.Get("/jobs", jobHandler.GetWorkerJobs)
	workerAPI.Post("/jobs/:id/complete", jobHandler.CompleteJob)
	workerAPI.Post("/jobs/:id/fail", jobHandler.FailJob)

	go func() {
		cleanupTicker := time.NewTicker(10 * time.Second)
		defer cleanupTicker.Stop()

		for range cleanupTicker.C {
			offlineWorkers := workerPool.CheckOfflineWorkers(ctx)
			for _, workerID := range offlineWorkers {
				log.Printf("Worker %s is offline, requeuing jobs", workerID)
				job := jobQueue.AssignJob(workerID)
				if job != nil {
					jobQueue.UpdateJobStatus(job.ID, models.JobStatusPending, "", "Worker went offline, requeued")
				}
			}
		}
	}()

	go func() {
		requeueTicker := time.NewTicker(30 * time.Second)
		defer requeueTicker.Stop()

		for range requeueTicker.C {
			timedOutJobs := jobQueue.GetTimedOutJobs()
			for _, job := range timedOutJobs {
				log.Printf("Job %s timed out, requeuing", job.ID)
				jobQueue.UpdateJobStatus(job.ID, models.JobStatusPending, "", "Job timed out")
			}
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		if err := app.Listen(":" + gatewayPort); err != nil {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	log.Printf("Gateway started on port %s", gatewayPort)

	<-quit
	log.Println("Shutting down server...")
	if err := app.Shutdown(); err != nil {
		log.Printf("Error during shutdown: %v", err)
	}
	log.Println("Server stopped")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		var intValue int
		if _, err := fmt.Sscanf(value, "%d", &intValue); err == nil {
			return intValue
		}
	}
	return defaultValue
}
