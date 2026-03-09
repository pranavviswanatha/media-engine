package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

const (
	BucketInputVideos  = "input-videos"
	BucketSubtitles    = "subtitles"
	BucketOutputVideos = "output-videos"
)

type MinIOClient struct {
	client    *minio.Client
	endpoint  string
	accessKey string
	secretKey string
}

func NewMinIOClient(endpoint, accessKey, secretKey string) (*MinIOClient, error) {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: false,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create minio client: %w", err)
	}

	return &MinIOClient{
		client:    client,
		endpoint:  endpoint,
		accessKey: accessKey,
		secretKey: secretKey,
	}, nil
}

func (m *MinIOClient) DownloadFile(ctx context.Context, bucket, objectName, filepath string) error {
	err := m.client.FGetObject(ctx, bucket, objectName, filepath, minio.GetObjectOptions{})
	if err != nil {
		return fmt.Errorf("failed to download file: %w", err)
	}
	return nil
}

func (m *MinIOClient) UploadFile(ctx context.Context, bucket, objectName, filepath string) error {
	_, err := m.client.FPutObject(ctx, bucket, objectName, filepath, minio.PutObjectOptions{
		ContentType: "application/octet-stream",
	})
	if err != nil {
		return fmt.Errorf("failed to upload file: %w", err)
	}
	return nil
}

func (m *MinIOClient) GetEndpoint() string {
	return m.endpoint
}

func (m *MinIOClient) GetCredentials() (string, string) {
	return m.accessKey, m.secretKey
}

type GatewayClient struct {
	baseURL string
	client  *http.Client
}

func NewGatewayClient(baseURL string) *GatewayClient {
	return &GatewayClient{
		baseURL: baseURL,
		client: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

type WorkerRegisterRequest struct {
	WorkerID     string   `json:"worker_id"`
	Capabilities []string `json:"capabilities,omitempty"`
}

type WorkerRegisterResponse struct {
	ID            string    `json:"id"`
	Status        string    `json:"status"`
	LastHeartbeat time.Time `json:"last_heartbeat"`
}

func (g *GatewayClient) RegisterWorker(workerID string) (*WorkerRegisterResponse, error) {
	reqBody, err := json.Marshal(WorkerRegisterRequest{
		WorkerID:     workerID,
		Capabilities: []string{"overlay", "transcode", "extract"},
	})
	if err != nil {
		return nil, err
	}

	resp, err := g.client.Post(g.baseURL+"/api/v1/workers/register", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to register worker: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("registration failed: %s", string(body))
	}

	var result WorkerRegisterResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return &result, nil
}

func (g *GatewayClient) Heartbeat(workerID string) error {
	req, err := http.NewRequest(http.MethodPost, g.baseURL+"/api/v1/workers/"+workerID+"/heartbeat", nil)
	if err != nil {
		return err
	}

	resp, err := g.client.Do(req)
	if err != nil {
		return fmt.Errorf("heartbeat failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("heartbeat returned status: %d", resp.StatusCode)
	}

	return nil
}

type WorkerDisconnectRequest struct {
	Stats WorkerStats `json:"stats"`
}

type WorkerStats struct {
	JobsCompleted int   `json:"jobs_completed"`
	UptimeSeconds int64 `json:"uptime_seconds"`
}

func (g *GatewayClient) Disconnect(workerID string, jobsCompleted int, uptimeSeconds int64) error {
	reqBody, err := json.Marshal(WorkerDisconnectRequest{
		Stats: WorkerStats{
			JobsCompleted: jobsCompleted,
			UptimeSeconds: uptimeSeconds,
		},
	})
	if err != nil {
		return err
	}

	resp, err := g.client.Post(g.baseURL+"/api/v1/workers/"+workerID+"/disconnect", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		return fmt.Errorf("disconnect failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("disconnect returned status: %d", resp.StatusCode)
	}

	return nil
}

type JobResponse struct {
	ID             string `json:"id"`
	Type           string `json:"type"`
	Status         string `json:"status"`
	InputVideoID   string `json:"input_video_id"`
	SubtitleID     string `json:"subtitle_id,omitempty"`
	OutputVideoID  string `json:"output_video_id,omitempty"`
	ErrorMessage   string `json:"error_message,omitempty"`
	AssignedWorker string `json:"assigned_worker,omitempty"`
}

type PollJobResponse struct {
	Job *JobResponse `json:"job"`
}

func (g *GatewayClient) PollForJob(workerID string) (*JobResponse, error) {
	resp, err := g.client.Get(g.baseURL + "/api/v1/worker/jobs?worker_id=" + workerID)
	if err != nil {
		return nil, fmt.Errorf("failed to poll for job: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("poll returned status: %d", resp.StatusCode)
	}

	var result PollJobResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return result.Job, nil
}

type CompleteJobRequest struct {
	OutputVideoID string `json:"output_video_id"`
}

func (g *GatewayClient) CompleteJob(jobID string, outputVideoID string) error {
	reqBody, err := json.Marshal(CompleteJobRequest{
		OutputVideoID: outputVideoID,
	})
	if err != nil {
		return err
	}

	resp, err := g.client.Post(g.baseURL+"/api/v1/worker/jobs/"+jobID+"/complete", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		return fmt.Errorf("failed to complete job: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("complete job returned status: %d", resp.StatusCode)
	}

	return nil
}

type FailJobRequest struct {
	ErrorMessage string `json:"error_message"`
}

func (g *GatewayClient) FailJob(jobID string, errorMessage string) error {
	reqBody, err := json.Marshal(FailJobRequest{
		ErrorMessage: errorMessage,
	})
	if err != nil {
		return err
	}

	resp, err := g.client.Post(g.baseURL+"/api/v1/worker/jobs/"+jobID+"/fail", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		return fmt.Errorf("failed to fail job: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fail job returned status: %d", resp.StatusCode)
	}

	return nil
}

func UploadFileToURL(url string, filepath string) error {
	file, err := os.Open(filepath)
	if err != nil {
		return err
	}
	defer file.Close()

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", filepath)
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, file); err != nil {
		return err
	}
	writer.Close()

	req, err := http.NewRequest(http.MethodPost, url, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("upload failed with status: %d", resp.StatusCode)
	}

	return nil
}

func GetWorkerID() string {
	hostname, err := os.Hostname()
	if err != nil {
		return uuid.New().String()
	}
	return hostname
}
