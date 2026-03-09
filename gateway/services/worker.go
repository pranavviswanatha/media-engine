package services

import (
	"context"
	"sync"
	"time"

	"github.com/media-pipeline/gateway/models"
)

type WorkerPool struct {
	workers         map[string]*models.Worker
	mu              sync.RWMutex
	heartbeatWindow time.Duration
}

func NewWorkerPool(heartbeatTimeoutSeconds int) *WorkerPool {
	return &WorkerPool{
		workers:         make(map[string]*models.Worker),
		heartbeatWindow: time.Duration(heartbeatTimeoutSeconds) * time.Second,
	}
}

func (wp *WorkerPool) RegisterWorker(req *models.WorkerRegisterRequest) *models.Worker {
	wp.mu.Lock()
	defer wp.mu.Unlock()

	now := time.Now()
	worker := &models.Worker{
		ID:            req.WorkerID,
		Status:        models.WorkerStatusIdle,
		LastHeartbeat: now,
		StartedAt:     now,
		UptimeSeconds: 0,
		JobsCompleted: 0,
		Version:       req.Version,
		Capabilities:  req.Capabilities,
	}

	wp.workers[req.WorkerID] = worker
	return worker
}

func (wp *WorkerPool) Heartbeat(workerID string) (*models.Worker, bool) {
	wp.mu.Lock()
	defer wp.mu.Unlock()

	worker, exists := wp.workers[workerID]
	if !exists {
		return nil, false
	}

	worker.LastHeartbeat = time.Now()
	if worker.Status == models.WorkerStatusOffline {
		worker.Status = models.WorkerStatusIdle
	}
	return worker, true
}

func (wp *WorkerPool) UpdateWorkerStats(workerID string, jobsCompleted int) (*models.Worker, bool) {
	wp.mu.Lock()
	defer wp.mu.Unlock()

	worker, exists := wp.workers[workerID]
	if !exists {
		return nil, false
	}

	worker.JobsCompleted += jobsCompleted
	worker.LastHeartbeat = time.Now()
	return worker, true
}

func (wp *WorkerPool) GetWorker(workerID string) (*models.Worker, bool) {
	wp.mu.RLock()
	defer wp.mu.RUnlock()

	worker, exists := wp.workers[workerID]
	return worker, exists
}

func (wp *WorkerPool) GetAllWorkers() []*models.Worker {
	wp.mu.RLock()
	defer wp.mu.RUnlock()

	workers := make([]*models.Worker, 0, len(wp.workers))
	now := time.Now()
	for _, worker := range wp.workers {
		worker.UptimeSeconds = int64(now.Sub(worker.StartedAt).Seconds())
		workers = append(workers, worker)
	}
	return workers
}

func (wp *WorkerPool) GetIdleWorker() *models.Worker {
	wp.mu.Lock()
	defer wp.mu.Unlock()

	for _, worker := range wp.workers {
		if worker.Status == models.WorkerStatusIdle && !wp.isWorkerTimedOut(worker) {
			worker.Status = models.WorkerStatusBusy
			return worker
		}
	}
	return nil
}

func (wp *WorkerPool) SetWorkerIdle(workerID string) {
	wp.mu.Lock()
	defer wp.mu.Unlock()

	if worker, exists := wp.workers[workerID]; exists {
		worker.Status = models.WorkerStatusIdle
		worker.CurrentJobID = ""
	}
}

func (wp *WorkerPool) SetWorkerBusy(workerID string, jobID string) {
	wp.mu.Lock()
	defer wp.mu.Unlock()

	if worker, exists := wp.workers[workerID]; exists {
		worker.Status = models.WorkerStatusBusy
		worker.CurrentJobID = jobID
	}
}

func (wp *WorkerPool) RemoveWorker(workerID string) {
	wp.mu.Lock()
	defer wp.mu.Unlock()

	delete(wp.workers, workerID)
}

func (wp *WorkerPool) DisconnectWorker(workerID string, jobsCompleted int) ([]string, *models.Job) {
	wp.mu.Lock()
	defer wp.mu.Unlock()

	worker, exists := wp.workers[workerID]
	if !exists {
		return nil, nil
	}

	worker.Status = models.WorkerStatusDisconnected
	worker.JobsCompleted = jobsCompleted
	worker.LastHeartbeat = time.Now()

	var requeuedJob *models.Job

	return nil, requeuedJob
}

func (wp *WorkerPool) GetWorkerJob(workerID string, jobQueue *JobQueue) *models.Job {
	wp.mu.Lock()
	worker, exists := wp.workers[workerID]
	if !exists {
		wp.mu.Unlock()
		return nil
	}

	if worker.Status != models.WorkerStatusIdle {
		wp.mu.Unlock()
		return nil
	}
	worker.Status = models.WorkerStatusBusy
	wp.mu.Unlock()

	job := jobQueue.AssignJob(workerID)
	if job == nil {
		wp.mu.Lock()
		worker.Status = models.WorkerStatusIdle
		wp.mu.Unlock()
		return nil
	}

	wp.mu.Lock()
	worker.CurrentJobID = job.ID
	wp.mu.Unlock()

	return job
}

func (wp *WorkerPool) CheckOfflineWorkers(ctx context.Context) []string {
	wp.mu.Lock()
	defer wp.mu.Unlock()

	var offlineWorkers []string
	cutoff := time.Now().Add(-wp.heartbeatWindow)

	for id, worker := range wp.workers {
		if worker.LastHeartbeat.Before(cutoff) &&
			worker.Status != models.WorkerStatusOffline &&
			worker.Status != models.WorkerStatusDisconnected {
			worker.Status = models.WorkerStatusOffline
			offlineWorkers = append(offlineWorkers, id)
		}
	}

	return offlineWorkers
}

func (wp *WorkerPool) isWorkerTimedOut(worker *models.Worker) bool {
	return time.Now().Sub(worker.LastHeartbeat) > wp.heartbeatWindow
}
