package services

import (
	"testing"

	"github.com/media-pipeline/gateway/models"
)

func TestWorkerPool_RegisterWorker(t *testing.T) {
	pool := NewWorkerPool(15)

	req := &models.WorkerRegisterRequest{
		WorkerID:     "worker-1",
		Capabilities: []string{"overlay", "transcode"},
	}

	worker := pool.RegisterWorker(req)

	if worker == nil {
		t.Fatal("RegisterWorker() returned nil")
	}

	if worker.ID != "worker-1" {
		t.Errorf("RegisterWorker() ID = %v, want worker-1", worker.ID)
	}

	if worker.Status != models.WorkerStatusIdle {
		t.Errorf("RegisterWorker() status = %v, want %v", worker.Status, models.WorkerStatusIdle)
	}

	if worker.JobsCompleted != 0 {
		t.Errorf("RegisterWorker() jobs_completed = %v, want 0", worker.JobsCompleted)
	}
}

func TestWorkerPool_Heartbeat(t *testing.T) {
	pool := NewWorkerPool(15)

	req := &models.WorkerRegisterRequest{
		WorkerID: "worker-1",
	}
	pool.RegisterWorker(req)

	worker, exists := pool.Heartbeat("worker-1")
	if !exists {
		t.Error("Heartbeat() should find worker")
	}

	if worker.ID != "worker-1" {
		t.Errorf("Heartbeat() ID = %v, want worker-1", worker.ID)
	}
}

func TestWorkerPool_Heartbeat_NotFound(t *testing.T) {
	pool := NewWorkerPool(15)

	_, exists := pool.Heartbeat("non-existent-worker")
	if exists {
		t.Error("Heartbeat() should not find non-existent worker")
	}
}

func TestWorkerPool_GetWorker(t *testing.T) {
	pool := NewWorkerPool(15)

	req := &models.WorkerRegisterRequest{
		WorkerID: "worker-1",
	}
	pool.RegisterWorker(req)

	worker, exists := pool.GetWorker("worker-1")
	if !exists {
		t.Error("GetWorker() should find worker")
	}

	if worker.ID != "worker-1" {
		t.Errorf("GetWorker() ID = %v, want worker-1", worker.ID)
	}
}

func TestWorkerPool_GetAllWorkers(t *testing.T) {
	pool := NewWorkerPool(15)

	pool.RegisterWorker(&models.WorkerRegisterRequest{WorkerID: "worker-1"})
	pool.RegisterWorker(&models.WorkerRegisterRequest{WorkerID: "worker-2"})

	workers := pool.GetAllWorkers()
	if len(workers) != 2 {
		t.Errorf("GetAllWorkers() count = %v, want 2", len(workers))
	}
}

func TestWorkerPool_SetWorkerBusy(t *testing.T) {
	pool := NewWorkerPool(15)

	pool.RegisterWorker(&models.WorkerRegisterRequest{WorkerID: "worker-1"})

	pool.SetWorkerBusy("worker-1", "job-123")

	worker, _ := pool.GetWorker("worker-1")
	if worker.Status != models.WorkerStatusBusy {
		t.Errorf("SetWorkerBusy() status = %v, want %v", worker.Status, models.WorkerStatusBusy)
	}
	if worker.CurrentJobID != "job-123" {
		t.Errorf("SetWorkerBusy() current_job_id = %v, want job-123", worker.CurrentJobID)
	}
}

func TestWorkerPool_SetWorkerIdle(t *testing.T) {
	pool := NewWorkerPool(15)

	pool.RegisterWorker(&models.WorkerRegisterRequest{WorkerID: "worker-1"})
	pool.SetWorkerBusy("worker-1", "job-123")

	pool.SetWorkerIdle("worker-1")

	worker, _ := pool.GetWorker("worker-1")
	if worker.Status != models.WorkerStatusIdle {
		t.Errorf("SetWorkerIdle() status = %v, want %v", worker.Status, models.WorkerStatusIdle)
	}
	if worker.CurrentJobID != "" {
		t.Errorf("SetWorkerIdle() current_job_id = %v, want empty", worker.CurrentJobID)
	}
}

func TestWorkerPool_RemoveWorker(t *testing.T) {
	pool := NewWorkerPool(15)

	pool.RegisterWorker(&models.WorkerRegisterRequest{WorkerID: "worker-1"})

	pool.RemoveWorker("worker-1")

	_, exists := pool.GetWorker("worker-1")
	if exists {
		t.Error("RemoveWorker() should remove worker")
	}
}

func TestWorkerPool_GetIdleWorker(t *testing.T) {
	pool := NewWorkerPool(15)

	pool.RegisterWorker(&models.WorkerRegisterRequest{WorkerID: "worker-1"})
	pool.RegisterWorker(&models.WorkerRegisterRequest{WorkerID: "worker-2"})
	pool.SetWorkerBusy("worker-1", "job-123")

	idleWorker := pool.GetIdleWorker()
	if idleWorker == nil {
		t.Fatal("GetIdleWorker() should return idle worker")
	}

	if idleWorker.ID != "worker-2" {
		t.Errorf("GetIdleWorker() ID = %v, want worker-2", idleWorker.ID)
	}
}
