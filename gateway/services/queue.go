package services

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/media-pipeline/gateway/models"
)

type JobQueue struct {
	jobs       map[string]*models.Job
	pending    []string
	mu         sync.RWMutex
	jobTimeout time.Duration
}

func NewJobQueue(timeoutMinutes int) *JobQueue {
	return &JobQueue{
		jobs:       make(map[string]*models.Job),
		pending:    make([]string, 0),
		jobTimeout: time.Duration(timeoutMinutes) * time.Minute,
	}
}

func (q *JobQueue) CreateJob(req *models.SubmitJobRequest) *models.Job {
	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now()
	job := &models.Job{
		ID:           uuid.New().String(),
		Type:         req.Type,
		Status:       models.JobStatusPending,
		InputVideoID: req.InputVideoID,
		SubtitleID:   req.SubtitleID,
		CreatedAt:    now,
		UpdatedAt:    now,
		RetryCount:   0,
	}

	q.jobs[job.ID] = job
	q.pending = append(q.pending, job.ID)

	return job
}

func (q *JobQueue) GetJob(jobID string) (*models.Job, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	job, exists := q.jobs[jobID]
	return job, exists
}

func (q *JobQueue) GetAllJobs() []*models.Job {
	q.mu.RLock()
	defer q.mu.RUnlock()

	jobs := make([]*models.Job, 0, len(q.jobs))
	for _, job := range q.jobs {
		jobs = append(jobs, job)
	}
	return jobs
}

func (q *JobQueue) GetPendingJobs() []*models.Job {
	q.mu.RLock()
	defer q.mu.RUnlock()

	var jobs []*models.Job
	for _, jobID := range q.pending {
		job := q.jobs[jobID]
		if job != nil && job.Status == models.JobStatusPending {
			jobs = append(jobs, job)
		}
	}
	return jobs
}

func (q *JobQueue) AssignJob(workerID string) *models.Job {
	q.mu.Lock()
	defer q.mu.Unlock()

	for i, jobID := range q.pending {
		job := q.jobs[jobID]
		if job != nil && job.Status == models.JobStatusPending {
			job.Status = models.JobStatusAssigned
			job.AssignedWorker = workerID
			job.UpdatedAt = time.Now()
			q.pending = append(q.pending[:i], q.pending[i+1:]...)
			return job
		}
	}
	return nil
}

func (q *JobQueue) UpdateJobStatus(jobID string, status models.JobStatus, outputVideoID, errorMessage string) (*models.Job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	job, exists := q.jobs[jobID]
	if !exists {
		return nil, false
	}

	job.Status = status
	job.UpdatedAt = time.Now()

	if outputVideoID != "" {
		job.OutputVideoID = outputVideoID
	}
	if errorMessage != "" {
		job.ErrorMessage = errorMessage
	}

	if status == models.JobStatusPending {
		q.pending = append(q.pending, jobID)
	}

	return job, true
}

func (q *JobQueue) MarkJobProcessing(jobID string) (*models.Job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	job, exists := q.jobs[jobID]
	if !exists {
		return nil, false
	}

	job.Status = models.JobStatusProcessing
	job.UpdatedAt = time.Now()
	return job, true
}

func (q *JobQueue) IncrementRetry(jobID string) (*models.Job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	job, exists := q.jobs[jobID]
	if !exists {
		return nil, false
	}

	job.RetryCount++
	job.Status = models.JobStatusPending
	job.UpdatedAt = time.Now()
	q.pending = append(q.pending, jobID)

	return job, true
}

func (q *JobQueue) GetTimedOutJobs() []*models.Job {
	q.mu.RLock()
	defer q.mu.RUnlock()

	var timedOut []*models.Job
	cutoff := time.Now().Add(-q.jobTimeout)

	for _, job := range q.jobs {
		if (job.Status == models.JobStatusAssigned || job.Status == models.JobStatusProcessing) &&
			job.UpdatedAt.Before(cutoff) {
			timedOut = append(timedOut, job)
		}
	}
	return timedOut
}

func (q *JobQueue) RequeueTimedOutJobs(ctx context.Context) {
	timedOut := q.GetTimedOutJobs()
	for _, job := range timedOut {
		q.UpdateJobStatus(job.ID, models.JobStatusPending, "", "Job timed out, requeued")
	}
}
