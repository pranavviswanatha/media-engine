package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/media-pipeline/worker/client"
	"github.com/media-pipeline/worker/tasks"
)

const (
	BucketInputVideos  = "input-videos"
	BucketSubtitles    = "subtitles"
	BucketOutputVideos = "output-videos"

	PollInterval      = 5 * time.Second
	HeartbeatInterval = 5 * time.Second
)

var (
	workerVersion         = "1.0.0"
	jobsCompleted   int32 = 0
	startedAt       time.Time
	isShuttingDown  bool = false
	currentJobID    string
	currentJobMutex sync.Mutex
)

func main() {
	gatewayURL := getEnv("GATEWAY_URL", "http://gateway:8080")
	minioEndpoint := getEnv("MINIO_ENDPOINT", "minio:9000")
	minioAccessKey := getEnv("MINIO_ACCESS_KEY", "minioadmin")
	minioSecretKey := getEnv("MINIO_SECRET_KEY", "minioadmin")
	workerID := getEnv("WORKER_ID", client.GetWorkerID())

	startedAt = time.Now()

	log.Printf("Starting worker: %s (version: %s)", workerID, workerVersion)
	log.Printf("Gateway URL: %s", gatewayURL)
	log.Printf("MinIO Endpoint: %s", minioEndpoint)

	minioClient, err := client.NewMinIOClient(minioEndpoint, minioAccessKey, minioSecretKey)
	if err != nil {
		log.Fatalf("Failed to create MinIO client: %v", err)
	}

	gatewayClient := client.NewGatewayClient(gatewayURL)

	_, err = gatewayClient.RegisterWorker(workerID)
	if err != nil {
		log.Printf("Warning: Failed to register with gateway: %v", err)
	} else {
		log.Printf("Registered with gateway successfully")
	}

	workDir := "/tmp/media-work"
	os.MkdirAll(workDir, 0755)

	taskRunner := tasks.NewTaskRunner()

	heartbeatTicker := time.NewTicker(HeartbeatInterval)
	defer heartbeatTicker.Stop()

	pollTicker := time.NewTicker(PollInterval)
	defer pollTicker.Stop()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		for {
			select {
			case <-heartbeatTicker.C:
				if isShuttingDown {
					continue
				}
				if err := gatewayClient.Heartbeat(workerID); err != nil {
					log.Printf("Heartbeat failed: %v", err)
				}
			case <-quit:
				log.Println("Shutdown signal received")
				gracefulShutdown(gatewayClient, workerID)
				return
			}
		}
	}()

	log.Println("Worker is running. Polling for jobs...")

	for {
		if isShuttingDown {
			log.Println("Worker is shutting down, stopping job polling...")
			break
		}

		select {
		case <-pollTicker.C:
			if isShuttingDown {
				continue
			}

			job, err := gatewayClient.PollForJob(workerID)
			if err != nil {
				log.Printf("Error polling for job: %v", err)
				continue
			}

			if job == nil {
				continue
			}

			log.Printf("Received job: %s (type: %s)", job.ID, job.Type)

			currentJobMutex.Lock()
			currentJobID = job.ID
			currentJobMutex.Unlock()

			if err := processJob(minioClient, gatewayClient, taskRunner, job); err != nil {
				log.Printf("Job %s failed: %v", job.ID, err)
			} else {
				atomic.AddInt32(&jobsCompleted, 1)
			}

			currentJobMutex.Lock()
			currentJobID = ""
			currentJobMutex.Unlock()

		case <-quit:
			log.Println("Shutdown signal received in main loop")
			gracefulShutdown(gatewayClient, workerID)
			return
		}
	}
}

func gracefulShutdown(gatewayClient *client.GatewayClient, workerID string) {
	if isShuttingDown {
		return
	}
	isShuttingDown = true

	log.Println("Performing graceful shutdown...")

	currentJobMutex.Lock()
	jobID := currentJobID
	currentJobMutex.Unlock()

	if jobID != "" {
		log.Printf("Waiting for current job %s to finish (or mark as failed)...", jobID)
		time.Sleep(2 * time.Second)
	}

	completed := atomic.LoadInt32(&jobsCompleted)
	uptime := int64(time.Since(startedAt).Seconds())

	log.Printf("Worker stats - Jobs completed: %d, Uptime: %ds", completed, uptime)

	err := gatewayClient.Disconnect(workerID, int(completed), uptime)
	if err != nil {
		log.Printf("Failed to send disconnect to gateway: %v", err)
	} else {
		log.Println("Successfully notified gateway of disconnect")
	}

	log.Println("Worker shutdown complete")
}

func processJob(minioClient *client.MinIOClient, gatewayClient *client.GatewayClient, taskRunner *tasks.TaskRunner, job *client.JobResponse) error {
	ctx := context.Background()

	inputFilename := job.InputVideoID + ".mp4"
	inputPath := taskRunner.GetWorkDir() + "/" + inputFilename

	log.Printf("Downloading input video: %s", job.InputVideoID)
	if err := minioClient.DownloadFile(ctx, BucketInputVideos, job.InputVideoID, inputPath); err != nil {
		gatewayClient.FailJob(job.ID, fmt.Sprintf("Failed to download input: %v", err))
		return err
	}

	var subtitlePath string
	if job.SubtitleID != "" {
		subtitleFilename := job.SubtitleID + ".srt"
		subtitlePath = taskRunner.GetWorkDir() + "/" + subtitleFilename
		log.Printf("Downloading subtitle: %s", job.SubtitleID)
		if err := minioClient.DownloadFile(ctx, BucketSubtitles, job.SubtitleID, subtitlePath); err != nil {
			gatewayClient.FailJob(job.ID, fmt.Sprintf("Failed to download subtitle: %v", err))
			return err
		}
	}

	taskType := tasks.TaskType(job.Type)
	outputFilename, err := taskRunner.RunTask(taskType, inputPath, subtitlePath, job.InputVideoID, job.SubtitleID)
	if err != nil {
		gatewayClient.FailJob(job.ID, fmt.Sprintf("Task execution failed: %v", err))
		return err
	}

	outputPath := taskRunner.GetWorkDir() + "/" + outputFilename
	log.Printf("Uploading output: %s", outputFilename)
	if err := minioClient.UploadFile(ctx, BucketOutputVideos, outputFilename, outputPath); err != nil {
		gatewayClient.FailJob(job.ID, fmt.Sprintf("Failed to upload output: %v", err))
		return err
	}

	if err := gatewayClient.CompleteJob(job.ID, outputFilename); err != nil {
		log.Printf("Failed to complete job: %v", err)
		return err
	}

	taskRunner.Cleanup(inputFilename)
	if job.SubtitleID != "" {
		taskRunner.Cleanup(job.SubtitleID + ".srt")
	}
	taskRunner.Cleanup(outputFilename)

	log.Printf("Job %s completed successfully", job.ID)
	return nil
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
