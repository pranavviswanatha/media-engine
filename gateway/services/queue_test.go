package services

import (
	"testing"

	"github.com/media-pipeline/gateway/models"
)

func TestJobQueue_CreateJob(t *testing.T) {
	queue := NewJobQueue(30)

	req := &models.SubmitJobRequest{
		Type:         models.JobTypeTranscode,
		InputVideoID: "test-video-123",
	}

	job := queue.CreateJob(req)

	if job == nil {
		t.Fatal("CreateJob() returned nil")
	}

	if job.ID == "" {
		t.Error("CreateJob() job ID should not be empty")
	}

	if job.Type != models.JobTypeTranscode {
		t.Errorf("CreateJob() type = %v, want %v", job.Type, models.JobTypeTranscode)
	}

	if job.Status != models.JobStatusPending {
		t.Errorf("CreateJob() status = %v, want %v", job.Status, models.JobStatusPending)
	}

	if job.InputVideoID != "test-video-123" {
		t.Errorf("CreateJob() input_video_id = %v, want test-video-123", job.InputVideoID)
	}
}

func TestJobQueue_GetJob(t *testing.T) {
	queue := NewJobQueue(30)

	req := &models.SubmitJobRequest{
		Type:         models.JobTypeOverlay,
		InputVideoID: "video-123",
		SubtitleID:   "subs-456",
	}

	createdJob := queue.CreateJob(req)

	retrievedJob, exists := queue.GetJob(createdJob.ID)
	if !exists {
		t.Error("GetJob() should find the job")
	}

	if retrievedJob.ID != createdJob.ID {
		t.Errorf("GetJob() ID = %v, want %v", retrievedJob.ID, createdJob.ID)
	}
}

func TestJobQueue_GetJob_NotFound(t *testing.T) {
	queue := NewJobQueue(30)

	_, exists := queue.GetJob("non-existent-id")
	if exists {
		t.Error("GetJob() should not find non-existent job")
	}
}

func TestJobQueue_AssignJob(t *testing.T) {
	queue := NewJobQueue(30)

	req := &models.SubmitJobRequest{
		Type:         models.JobTypeExtract,
		InputVideoID: "video-123",
	}

	queue.CreateJob(req)

	job := queue.AssignJob("worker-1")
	if job == nil {
		t.Fatal("AssignJob() should return a job")
	}

	if job.Status != models.JobStatusAssigned {
		t.Errorf("AssignJob() status = %v, want %v", job.Status, models.JobStatusAssigned)
	}

	if job.AssignedWorker != "worker-1" {
		t.Errorf("AssignJob() worker = %v, want worker-1", job.AssignedWorker)
	}
}

func TestJobQueue_AssignJob_NoPendingJobs(t *testing.T) {
	queue := NewJobQueue(30)

	job := queue.AssignJob("worker-1")
	if job != nil {
		t.Error("AssignJob() should return nil when no pending jobs")
	}
}

func TestJobQueue_UpdateJobStatus(t *testing.T) {
	queue := NewJobQueue(30)

	req := &models.SubmitJobRequest{
		Type:         models.JobTypeTranscode,
		InputVideoID: "video-123",
	}
	job := queue.CreateJob(req)

	updatedJob, success := queue.UpdateJobStatus(job.ID, models.JobStatusCompleted, "output-123", "")
	if !success {
		t.Error("UpdateJobStatus() should succeed")
	}

	if updatedJob.Status != models.JobStatusCompleted {
		t.Errorf("UpdateJobStatus() status = %v, want %v", updatedJob.Status, models.JobStatusCompleted)
	}

	if updatedJob.OutputVideoID != "output-123" {
		t.Errorf("UpdateJobStatus() output_id = %v, want output-123", updatedJob.OutputVideoID)
	}
}

func TestJobQueue_GetTimedOutJobs(t *testing.T) {
	queue := NewJobQueue(1)

	req := &models.SubmitJobRequest{
		Type:         models.JobTypeTranscode,
		InputVideoID: "video-123",
	}
	queue.CreateJob(req)

	_ = queue.AssignJob("worker-1")

	_ = queue.GetTimedOutJobs()
}
