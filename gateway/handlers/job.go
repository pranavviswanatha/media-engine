package handlers

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/media-pipeline/gateway/models"
	"github.com/media-pipeline/gateway/services"
)

type JobHandler struct {
	jobQueue    *services.JobQueue
	workerPool  *services.WorkerPool
	minioClient *services.MinIOClient
}

func NewJobHandler(jobQueue *services.JobQueue, workerPool *services.WorkerPool, minioClient *services.MinIOClient) *JobHandler {
	return &JobHandler{
		jobQueue:    jobQueue,
		workerPool:  workerPool,
		minioClient: minioClient,
	}
}

func (h *JobHandler) SubmitJob(c *fiber.Ctx) error {
	var req models.SubmitJobRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Invalid request body: " + err.Error(),
		})
	}

	if req.InputVideoID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "input_video_id is required",
		})
	}

	if req.Type == "" {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "job type is required",
		})
	}

	if req.Type != models.JobTypeOverlay && req.Type != models.JobTypeTranscode && req.Type != models.JobTypeExtract {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "invalid job type. must be 'overlay', 'transcode', or 'extract'",
		})
	}

	if req.Type == models.JobTypeOverlay && req.SubtitleID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "subtitle_id is required for overlay jobs",
		})
	}

	job := h.jobQueue.CreateJob(&req)

	return c.Status(fiber.StatusCreated).JSON(models.SubmitJobResponse{
		JobID: job.ID,
	})
}

func (h *JobHandler) GetJob(c *fiber.Ctx) error {
	jobID := c.Params("id")

	job, exists := h.jobQueue.GetJob(jobID)
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(models.ErrorResponse{
			Error: "job not found",
		})
	}

	response := fiber.Map{
		"id":              job.ID,
		"type":            job.Type,
		"status":          job.Status,
		"input_video_id":  job.InputVideoID,
		"subtitle_id":     job.SubtitleID,
		"output_video_id": job.OutputVideoID,
		"error_message":   job.ErrorMessage,
		"created_at":      job.CreatedAt,
		"updated_at":      job.UpdatedAt,
		"retry_count":     job.RetryCount,
	}

	if job.OutputVideoID != "" {
		url, err := h.minioClient.GetPresignedURL(c.Context(), services.BucketOutputVideos, job.OutputVideoID, time.Hour)
		if err == nil {
			response["output_url"] = url
		}
	}

	return c.JSON(response)
}

func (h *JobHandler) ListJobs(c *fiber.Ctx) error {
	jobs := h.jobQueue.GetAllJobs()
	return c.JSON(jobs)
}

func (h *JobHandler) RegisterWorker(c *fiber.Ctx) error {
	var req models.WorkerRegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Invalid request body: " + err.Error(),
		})
	}

	if req.WorkerID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "worker_id is required",
		})
	}

	worker := h.workerPool.RegisterWorker(&req)
	return c.JSON(worker)
}

func (h *JobHandler) WorkerHeartbeat(c *fiber.Ctx) error {
	workerID := c.Params("id")

	worker, exists := h.workerPool.Heartbeat(workerID)
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(models.ErrorResponse{
			Error: "worker not found",
		})
	}

	return c.JSON(worker)
}

func (h *JobHandler) GetWorkerJobs(c *fiber.Ctx) error {
	workerID := c.Query("worker_id")
	if workerID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "worker_id is required",
		})
	}

	job := h.workerPool.GetWorkerJob(workerID, h.jobQueue)
	if job == nil {
		return c.JSON(models.WorkerJobResponse{Job: nil})
	}

	h.jobQueue.MarkJobProcessing(job.ID)

	return c.JSON(models.WorkerJobResponse{Job: job})
}

func (h *JobHandler) CompleteJob(c *fiber.Ctx) error {
	jobID := c.Params("id")

	var req models.CompleteJobRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Invalid request body: " + err.Error(),
		})
	}

	job, exists := h.jobQueue.UpdateJobStatus(jobID, models.JobStatusCompleted, req.OutputVideoID, "")
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(models.ErrorResponse{
			Error: "job not found",
		})
	}

	h.workerPool.SetWorkerIdle(job.AssignedWorker)
	h.workerPool.UpdateWorkerStats(job.AssignedWorker, 1)

	return c.JSON(job)
}

func (h *JobHandler) FailJob(c *fiber.Ctx) error {
	jobID := c.Params("id")

	var req models.FailJobRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Invalid request body: " + err.Error(),
		})
	}

	job, exists := h.jobQueue.GetJob(jobID)
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(models.ErrorResponse{
			Error: "job not found",
		})
	}

	if job.RetryCount < 3 {
		h.jobQueue.IncrementRetry(jobID)
	} else {
		h.jobQueue.UpdateJobStatus(jobID, models.JobStatusFailed, "", req.ErrorMessage)
	}

	h.workerPool.SetWorkerIdle(job.AssignedWorker)

	return c.JSON(job)
}

func (h *JobHandler) ListWorkers(c *fiber.Ctx) error {
	workers := h.workerPool.GetAllWorkers()
	return c.JSON(workers)
}

func (h *JobHandler) GetWorker(c *fiber.Ctx) error {
	workerID := c.Params("id")

	worker, exists := h.workerPool.GetWorker(workerID)
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(models.ErrorResponse{
			Error: "worker not found",
		})
	}

	return c.JSON(worker)
}

func (h *JobHandler) DisconnectWorker(c *fiber.Ctx) error {
	workerID := c.Params("id")

	var req models.WorkerDisconnectRequest
	if err := c.BodyParser(&req); err != nil {
		req.Stats.JobsCompleted = 0
		req.Stats.UptimeSeconds = 0
	}

	_, job := h.workerPool.DisconnectWorker(workerID, req.Stats.JobsCompleted)

	if job != nil {
		h.jobQueue.UpdateJobStatus(job.ID, models.JobStatusPending, "", "Worker disconnected, job requeued")
	}

	return c.JSON(fiber.Map{
		"message":        "worker disconnected",
		"jobs_completed": req.Stats.JobsCompleted,
		"uptime_seconds": req.Stats.UptimeSeconds,
	})
}
