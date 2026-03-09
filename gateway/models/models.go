package models

import "time"

type JobType string

const (
	JobTypeOverlay   JobType = "overlay"
	JobTypeTranscode JobType = "transcode"
	JobTypeExtract   JobType = "extract"
)

type JobStatus string

const (
	JobStatusPending    JobStatus = "pending"
	JobStatusAssigned   JobStatus = "assigned"
	JobStatusProcessing JobStatus = "processing"
	JobStatusCompleted  JobStatus = "completed"
	JobStatusFailed     JobStatus = "failed"
)

type Job struct {
	ID             string    `json:"id"`
	Type           JobType   `json:"type"`
	Status         JobStatus `json:"status"`
	InputVideoID   string    `json:"input_video_id"`
	SubtitleID     string    `json:"subtitle_id,omitempty"`
	OutputVideoID  string    `json:"output_video_id,omitempty"`
	ErrorMessage   string    `json:"error_message,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	RetryCount     int       `json:"retry_count"`
	AssignedWorker string    `json:"assigned_worker,omitempty"`
}

type SubmitJobRequest struct {
	Type         JobType `json:"type"`
	InputVideoID string  `json:"input_video_id"`
	SubtitleID   string  `json:"subtitle_id,omitempty"`
	CallbackURL  string  `json:"callback_url,omitempty"`
}

type SubmitJobResponse struct {
	JobID string `json:"job_id"`
}

const (
	WorkerStatusIdle         = "idle"
	WorkerStatusBusy         = "busy"
	WorkerStatusOffline      = "offline"
	WorkerStatusDisconnected = "disconnected"
)

type Worker struct {
	ID            string    `json:"id"`
	Status        string    `json:"status"`
	LastHeartbeat time.Time `json:"last_heartbeat"`
	StartedAt     time.Time `json:"started_at"`
	UptimeSeconds int64     `json:"uptime_seconds"`
	JobsCompleted int       `json:"jobs_completed"`
	CurrentJobID  string    `json:"current_job_id,omitempty"`
	Version       string    `json:"version,omitempty"`
	Capabilities  []string  `json:"capabilities,omitempty"`
}

type WorkerRegisterRequest struct {
	WorkerID     string   `json:"worker_id"`
	Capabilities []string `json:"capabilities,omitempty"`
	Version      string   `json:"version,omitempty"`
}

type WorkerStats struct {
	JobsCompleted int   `json:"jobs_completed"`
	UptimeSeconds int64 `json:"uptime_seconds"`
}

type WorkerDisconnectRequest struct {
	Stats WorkerStats `json:"stats"`
}

type WorkerJobResponse struct {
	Job *Job `json:"job"`
}

type CompleteJobRequest struct {
	OutputVideoID string `json:"output_video_id"`
}

type FailJobRequest struct {
	ErrorMessage string `json:"error_message"`
}

type UploadResponse struct {
	FileID string `json:"file_id"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}
