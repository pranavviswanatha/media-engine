# Distributed Media Pipeline

A distributed video processing system that coordinates Worker Nodes to perform video operations via FFmpeg.

## Architecture

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│   Client    │────▶│API Gateway │◀───▶│   MinIO     │
└─────────────┘     └─────────────┘     └─────────────┘
                           │
              ┌────────────┴────────────┐
              ▼                         ▼
        ┌──────────┐              ┌──────────┐
        │ Worker 1 │              │ Worker 2 │
        └──────────┘              └──────────┘
```

## Prerequisites

- Docker
- Docker Compose
- curl (for testing)

## Full Setup

### 1. Clone / Navigate to Project

```bash
cd /path/to/media-engine
```

### 2. Start the Stack

```bash
docker-compose up --build
```

This builds and starts:
- **MinIO** (object storage) on port 9000
- **Gateway** (API server) on port 8080
- **Workers** (2 replicas) for processing

### 3. Verify Services are Running

```bash
# Check workers are registered
curl http://localhost:8080/api/v1/workers
```

Expected output:
```json
[
  {
    "id": "worker-xxx",
    "status": "idle",
    "jobs_completed": 0,
    "uptime_seconds": 10
  }
]
```

### 4. Test the Pipeline

#### Upload a video

```bash
curl -X POST -F "video=@your-video.mp4" http://localhost:8080/api/v1/upload
```

Returns:
```json
{"file_id": "abc-123"}
```

#### (Optional) Upload subtitles

```bash
curl -X POST -F "subtitle=@subs.srt" http://localhost:8080/api/v1/subtitles
```

Returns:
```json
{"file_id": "sub-456"}
```

#### Submit a job

```bash
# Transcode (480p)
curl -X POST http://localhost:8080/api/v1/jobs \
  -H "Content-Type: application/json" \
  -d '{"type": "transcode", "input_video_id": "abc-123"}'

# Or extract audio
curl -X POST http://localhost:8080/api/v1/jobs \
  -H "Content-Type: application/json" \
  -d '{"type": "extract", "input_video_id": "abc-123"}'

# Or overlay subtitles
curl -X POST http://localhost:8080/api/v1/jobs \
  -H "Content-Type: application/json" \
  -d '{"type": "overlay", "input_video_id": "abc-123", "subtitle_id": "sub-456"}'
```

Returns:
```json
{"job_id": "xyz-789"}
```

#### Check job status

```bash
curl http://localhost:8080/api/v1/jobs/xyz-789
```

When completed, returns:
```json
{
  "id": "xyz-789",
  "status": "completed",
  "output_video_id": "abc-123_transcode.mp4",
  "output_url": "http://minio:9000/output-videos/..."
}
```

### 5. Access Processed Files

**Option A: MinIO Console**
- URL: http://localhost:9001
- Login: `minioadmin` / `minioadmin`
- Browse: `output-videos` bucket

**Option B: Direct Download**
Replace `minio:9000` with `localhost:9000` in the output_url

## Stopping the Stack

```bash
docker-compose down
```

To remove all data:
```bash
docker-compose down -v
```

## Configuration

### Gateway

| Variable | Default | Description |
|----------|---------|-------------|
| `GATEWAY_PORT` | 8080 | HTTP port |
| `MINIO_ENDPOINT` | minio:9000 | MinIO address |
| `MINIO_ACCESS_KEY` | minioadmin | MinIO access key |
| `MINIO_SECRET_KEY` | minioadmin | MinIO secret key |
| `JOB_TIMEOUT_MINUTES` | 30 | Job timeout |

### Worker

| Variable | Default | Description |
|----------|---------|-------------|
| `GATEWAY_URL` | http://gateway:8080 | Gateway address |
| `MINIO_ENDPOINT` | minio:9000 | MinIO address |
| `WORKER_ID` | hostname | Worker identifier |

## Development

### Run with Mock FFmpeg

```bash
MOCK_FFMPEG=true docker-compose up
```

### Run Tests

```bash
cd gateway && go test ./...
cd worker && go test ./...
```

### Build Services

```bash
cd gateway && go build -o gateway .
cd worker && go build -o worker .
```

### Build with Docker

```bash
# Build gateway image
docker build -t media-gateway ./gateway

# Build worker image
docker build -t media-worker ./worker

# Or build all with docker-compose
docker-compose build
```

## Compiling Binaries Locally (Without Docker)

Requires: Go 1.21+

### 1. Install Go

Download from: https://go.dev/dl/

### 2. Build Gateway

```bash
cd gateway
go mod download
go build -o gateway .
```

### 3. Build Worker

```bash
cd worker
go mod download
go build -o worker .
```

### 4. Run Locally (Requires MinIO)

```bash
# Start MinIO first
docker run -d --name minio -p 9000:9000 -p 9001:9001 \
  -e MINIO_ROOT_USER=minioadmin \
  -e MINIO_ROOT_PASSWORD=minioadmin \
  minio/server /data --console-address ":9001"

# Run gateway
cd gateway
MINIO_ENDPOINT=localhost:9000 ./gateway

# Run worker (in another terminal)
cd worker
GATEWAY_URL=http://localhost:8080 MINIO_ENDPOINT=localhost:9000 ./worker
```
