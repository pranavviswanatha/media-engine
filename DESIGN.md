# Distributed Media Pipeline - Design Document

## 1. Architecture Overview

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│   Client    │────▶│API Gateway │◀───▶│   MinIO     │
└─────────────┘     └─────────────┘     └─────────────┘
                           │
              ┌────────────┴────────────┐
              ▼                         ▼
        ┌──────────┐              ┌──────────┐
        │ Worker 1 │              │ Worker 2 │
        │ (Node A) │              │ (Node B) │
        └──────────┘              └──────────┘
```

## 2. Component Design

### 2.1 API Gateway (Go + Fiber)

**Responsibilities:**
- Job submission and status tracking
- File upload handling to MinIO
- Worker registry and health monitoring
- Job queue management and assignment

**Technology:**
- Fiber (Express-style Go web framework)
- In-memory job queue with sync.Map
- HTTP long-poll for worker job fetching

**Ports:**
- Gateway: `8080`

### 2.2 Worker Node (Go)

**Responsibilities:**
- Register with gateway on startup
- Poll gateway for available jobs
- Download input files from MinIO
- Execute FFmpeg operations
- Upload output files to MinIO
- Report job completion/failure to gateway

**Technology:**
- Standard Go application
- FFmpeg for media processing
- MinIO SDK for S3 operations

### 2.3 Object Storage (MinIO)

**Responsibilities:**
- Store input videos
- Store subtitle files (.srt)
- Store output processed videos
- Provide presigned URLs for download

**Buckets:**
- `input-videos` - Raw uploaded videos
- `subtitles` - .srt subtitle files
- `output-videos` - Processed videos

## 3. Job Types

### 3.1 Overlay (Burn Subtitles)
```
ffmpeg -i {input_video} -vf "subtitles={srt_file}" {output_video}
```
- Downloads video and .srt from MinIO
- Burns subtitles into video
- Uploads result to MinIO

### 3.2 Transcode (Downscale to 480p)
```
ffmpeg -i {input_video} -vf scale=-2:480 -c:a copy {output_video}
```
- Downloads video from MinIO
- Scales to 480p (height), width auto-calculated (multiple of 2 for codec)
- Copies audio stream unchanged
- Uploads result to MinIO

### 3.3 Extract (Audio Extraction)
```
ffmpeg -i {input_video} -vn -acodec libmp3lame {output_audio}
```
- Downloads video from MinIO
- Strips video, extracts audio to MP3
- Uploads result to MinIO

## 4. Data Flow

### 4.1 Upload Flow
```
1. Client → POST /api/v1/upload → Gateway
2. Gateway → Upload to MinIO (input-videos bucket)
3. Gateway → Return video_id (MinIO object key)
```

### 4.2 Job Submission Flow
```
1. Client → POST /api/v1/jobs → Gateway
2. Gateway → Validate request, create job (status=pending)
3. Gateway → Assign to idle worker (status=assigned)
4. Gateway → Return job_id to client
```

### 4.3 Job Processing Flow
```
1. Worker → GET /api/v1/worker/jobs → Gateway (long-poll)
2. Gateway → Return assigned job
3. Worker → Download input from MinIO
4. Worker → Execute FFmpeg command
5. Worker → Upload output to MinIO
6. Worker → POST /api/v1/worker/jobs/{id}/complete → Gateway
7. Gateway → Update job status to completed
```

### 4.4 Result Retrieval Flow
```
1. Client → GET /api/v1/jobs/{id} → Gateway
2. Gateway → Return job status + output_url (presigned MinIO URL)
3. Client → Download from output_url
```

## 5. Elastic Orchestration

### 5.1 Worker Registration
- Worker starts → POST /api/v1/workers/register → Gateway
- Gateway adds worker to pool with `status=idle`
- Worker ID = container hostname (Docker)

### 5.2 Heartbeat Mechanism
- Worker sends heartbeat every 5 seconds
- Gateway tracks last_heartbeat timestamp
- Workers with no heartbeat for 15 seconds (3 misses) → marked offline
- Offline worker jobs → status=pending (requeued)

### 5.3 Graceful Worker Disconnect
- Worker sends DISCONNECT signal on shutdown (SIGTERM/SIGINT)
- Gateway marks worker as "disconnected" immediately
- If worker was processing a job, job is requeued for another worker
- Worker sends final stats (jobs completed, uptime) before disconnecting

### 5.4 Worker Stats Tracking

### 5.3 Job Assignment
- Gateway maintains worker pool map
- Jobs assigned to workers with `status=idle` (FIFO)
- Round-robin if multiple idle workers

## 6. Resiliency & Recovery

### 6.1 Job States
```
pending → assigned → processing → completed
                ↘           ↗
                 → failed →
```

### 6.2 Failure Handling
- **Worker crash**: Heartbeat timeout → jobs requeued
- **FFmpeg error**: stderr captured → job marked failed with error message
- **Timeout**: Job timeout configurable (default 30 min)
- **Retry**: Failed jobs can be retried up to 3 times

### 6.3 Recovery Strategy
| Scenario | Recovery Action |
|----------|-----------------|
| Worker dies mid-job | Heartbeat timeout → job reassigned to another worker |
| Gateway restarts | In-memory state lost (acceptable for demo) |
| MinIO unavailable | Job fails, retry when MinIO available |
| FFmpeg crash | Capture stderr, mark job failed |

## 7. API Specification

### 7.1 Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/api/v1/upload` | Upload video file |
| POST | `/api/v1/upload/:type` | Get presigned upload URL |
| POST | `/api/v1/subtitles` | Upload .srt file |
| POST | `/api/v1/jobs` | Submit processing job |
| GET | `/api/v1/jobs/:id` | Get job status |
| GET | `/api/v1/workers` | List active workers |
| GET | `/api/v1/workers/:id` | Get specific worker details |
| POST | `/api/v1/workers/register` | Worker registration |
| POST | `/api/v1/workers/:id/heartbeat` | Worker heartbeat |
| POST | `/api/v1/workers/:id/disconnect` | Worker graceful disconnect |
| GET | `/api/v1/worker/jobs` | Worker polls for jobs |
| POST | `/api/v1/worker/jobs/:id/complete` | Job completion |
| POST | `/api/v1/worker/jobs/:id/fail` | Job failure |

### 7.2 Request/Response Models

**Submit Job Request:**
```json
{
  "type": "overlay|transcode|extract",
  "input_video_id": "string",
  "subtitle_id": "string (required for overlay)",
  "callback_url": "string (optional)"
}
```

**Job Response:**
```json
{
  "id": "uuid",
  "type": "overlay",
  "status": "pending|assigned|processing|completed|failed",
  "input_video_id": "string",
  "output_video_id": "string|null",
  "error_message": "string|null",
  "created_at": "timestamp",
  "updated_at": "timestamp",
  "retry_count": 0
}
```

## 8. Configuration

### 8.1 Environment Variables

**Gateway:**
| Variable | Default | Description |
|----------|---------|-------------|
| `GATEWAY_PORT` | 8080 | HTTP port |
| `MINIO_ENDPOINT` | minio:9000 | MinIO address |
| `MINIO_ACCESS_KEY` | minioadmin | MinIO access |
| `MINIO_SECRET_KEY` | minioadmin | MinIO secret |
| `JOB_TIMEOUT_MINUTES` | 30 | Job timeout |
| `HEARTBEAT_INTERVAL_SEC` | 5 | Worker heartbeat |

**Worker:**
| Variable | Default | Description |
|----------|---------|-------------|
| `GATEWAY_URL` | http://gateway:8080 | Gateway address |
| `MINIO_ENDPOINT` | minio:9000 | MinIO address |
| `MINIO_ACCESS_KEY` | minioadmin | MinIO access |
| `MINIO_SECRET_KEY` | minioadmin | MinIO secret |
| `WORKER_ID` | hostname | Worker identifier |

## 9. Trade-offs & Design Decisions

### 9.1 In-Memory Queue
**Decision:** Use in-memory job queue instead of Redis/RabbitMQ

**Pros:**
- Simpler to set up
- Lower latency for job assignment
- No external dependencies for demo

**Cons:**
- Gateway restart loses pending jobs
- No persistence across restarts
- Not suitable for multi-gateway deployments

**Mitigation for Production:**
- Add Redis for job persistence
- Implement job checkpointing
- Use database for job state

### 9.2 HTTP Polling vs WebSocket
**Decision:** Use HTTP long-poll for worker job fetching

**Pros:**
- Simpler implementation
- Works through load balancers
- Easier to debug

**Cons:**
- Slight latency overhead
- More HTTP connections

### 9.3 Shared MinIO Buckets
**Decision:** All workers access same MinIO buckets

**Pros:**
- No file transfer between workers
- Centralized storage
- Easy to implement

**Cons:**
- Network bandwidth to MinIO
- Single point of failure (mitigated by MinIO clustering)

### 9.4 WebSocket Communication (Future Enhancement)

**Current Implementation:** HTTP polling for worker-gateway communication

**Proposed WebSocket Architecture:**
```
Worker                           Gateway
   │                               │
   │──── CONNECT /ws/worker ──────▶│ (WebSocket handshake)
   │◀──── 101 Switching ───────────│
   │                               │
   │──── WS: {"type":"register"}──▶│
   │◀──── WS: {"status":"ok"}──────│
   │                               │
   │──── WS: heartbeat ───────────▶│
   │                               │
   │◀──── WS: new_job ─────────────│ (instant push!)
   │                               │
   │──── WS: job_complete ────────▶│
   │                               │
```

**Benefits of WebSockets:**

| Benefit | Description |
|---------|-------------|
| Real-time | Jobs delivered instantly, no polling delay |
| Bidirectional | Gateway can push, workers can notify |
| Lower latency | No HTTP overhead for each request |
| Less traffic | Only send data when needed |
| Server push | Gateway can broadcast to all workers |

**Challenges with WebSockets:**

| Challenge | Solution |
|-----------|----------|
| Load balancer compatibility | Use sticky sessions or Layer 4 (TCP) load balancing |
| Reconnection handling | Implement exponential backoff reconnect |
| Connection state | Track connected workers in memory |
| Gateway restart | Workers auto-reconnect on gateway restart |
| Protocol complexity | More complex than HTTP polling |
| Debugging | Harder to inspect WebSocket messages vs HTTP |

**Implementation Considerations:**

1. **Message Protocol** - JSON messages over WebSocket:
   ```json
   {"type": "register", "worker_id": "xxx", "capabilities": ["overlay", "transcode", "extract"]}
   {"type": "heartbeat"}
   {"type": "job_result", "job_id": "xxx", "status": "completed", "output_id": "xxx"}
   {"type": "job", "job_id": "xxx", ...}
   ```

2. **Fiber WebSocket Support** - Use `github.com/gofiber/websocket`:
   ```go
   app.Get("/ws/worker/:id", websocket.New(workerHandler))
   ```

3. **When to Use HTTP vs WebSockets:**
   - Use HTTP polling for: Simple demos, low job frequency (< 10/min)
   - Use WebSockets for: High frequency, real-time needs, latency-critical

## 10. Future Enhancements

### 10.1 Production Readiness - Observability & Alerting

#### Metrics to Monitor
- Worker heartbeat latency
- Worker job processing duration
- Number of stuck jobs (jobs in `processing` state > 30 min)
- Queue depth (pending jobs count)

#### Alert Rules
1. **Worker Heartbeat Missing**: Alert when worker heartbeat > 15 seconds
2. **Job Stuck**: Alert when job in `processing` state > 30 minutes
3. **Worker Failure Rate**: Alert when > 3 jobs fail consecutively
4. **Queue Backup**: Alert when pending jobs > 100

#### Prometheus Metrics
```
- gateway_jobs_pending_total
- gateway_jobs_processing_total
- gateway_jobs_completed_total
- gateway_jobs_failed_total
- worker_heartbeat_latency_seconds
- worker_job_duration_seconds
- worker_jobs_completed_total
- worker_jobs_failed_total
- worker_uptime_seconds
```

#### Health Checks
- Gateway: `GET /api/v1/workers` (returns worker list)
- MinIO: `http://minio:9000/minio/health/live`
- Worker: Heartbeat endpoint

### 10.2 Scaling Strategy

#### Current Architecture (10 jobs/hour)
```
Gateway (1) → Worker Pool (2) → MinIO (1)
```

#### Scaling to 10,000 jobs/hour

##### 1. Horizontal Gateway Scaling
```
                    ┌─────────────┐
                    │ Load Balancer │
                    └─────────────┘
                     ▲     ▲     ▲
              ┌──────┘     │     └──────┐
              ▼            ▼            ▼
         Gateway       Gateway       Gateway
         (1)           (2)           (N)
              │            │            │
              └────────────┴────────────┘
                           │
              ┌────────────┴────────────┐
              ▼                         ▼
        Worker Pool               Redis/Queue
        (scales auto)              (persistence)
```

**Changes:**
- Replace in-memory queue with Redis
- Add load balancer (nginx/haproxy)
- Add PostgreSQL for job metadata

##### 2. Worker Pool Autoscaling
```yaml
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: worker-hpa
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: worker
  minReplicas: 2
  maxReplicas: 100
```

##### 3. MinIO Distributed Mode
```bash
minio server /data{1...4}
```

##### Scaling Improvements
| Component | Current | Scaled |
|-----------|---------|--------|
| Gateway | 1 (in-memory) | N (Redis-backed) |
| Workers | 2 (fixed) | 100+ (autoscaled) |
| Queue | In-memory | Redis |
| Storage | Single MinIO | Distributed MinIO |
| Database | None | PostgreSQL |

### 10.3 Agentic Orchestration

#### Current Design (Explicit Commands)
```
Client → POST /jobs {type: "overlay", input: "..."} → Gateway → Worker
```

#### Future: Agentic Orchestration
```
Client → "trim this video from 10-30s and burn subtitles" → Gateway Agent
```

##### 1. LLM Integration Layer
```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│   Client    │────▶│ Gateway +   │────▶│   Workers   │
│ (Natural    │     │   LLM       │     │ (Task       │
│  Language)  │     │   Agent     │     │  Executors) │
└─────────────┘     └─────────────┘     └─────────────┘
```

##### 2. Job Decomposition
```
Input: "trim video from 10-30s and burn subtitles"

Parsed Steps:
1. Job{type: "trim", input: "...", start: 10, end: 30} → output: "temp1.mp4"
2. Job{type: "overlay", input: "temp1.mp4", subtitle: "..."} → output: "final.mp4"

Graph:
[trim] ──▶ [overlay] ──▶ [output]
```

##### 3. API Extensions
```go
POST /api/v1/agent/analyze
// Input: {"request": "trim video from 10-30s and add subtitles"}
// Output: {"steps": [...], "graph": "..."}

POST /api/v1/agent/execute
// Input: {"request": "trim video from 10-30s and add subtitles"}
// Output: {"job_graph_id": "graph-123", "status": "processing"}

GET /api/v1/agent/jobs/:graph_id
// Output: {"status": "completed", "output_url": "..."}
```

##### 4. Multi-Step Job Pipeline
```go
type JobGraph struct {
    ID        string
    Steps     []JobStep
    Status    string
    RootJobID string
}

type JobStep struct {
    JobID       string
    Type        string
    DependsOn   []string
    InputFrom   string
}
```

##### 5. Worker Capabilities (Extensible)
```go
// Current workers handle:
// - overlay: Burn subtitles
// - transcode: Scale video
// - extract: Audio extraction

// Future workers could handle:
// - trim: Cut video segments
// - concatenate: Merge videos
// - filter: Apply video filters
// - watermark: Add watermarks
// - transcribe: Speech to text
```

### 10.4 Resiliency & Recovery

#### Current Implementation

| Failure Scenario | Recovery Mechanism |
|------------------|-------------------|
| Worker crashes | Heartbeat timeout (15s) → Jobs requeued |
| Worker graceful disconnect | Sends stats before disconnect, job requeued |
| Gateway restarts | In-memory state lost (demo limitation) |
| MinIO unavailable | Job fails, retry when MinIO available |
| FFmpeg crash | Capture stderr, mark job failed |
| Job timeout | 30 min timeout → Jobs requeued |

#### Production Recommendations
1. Redis for job persistence
2. Database for job metadata
3. Job checkpointing (save FFmpeg progress)
4. Dead letter queue for failed jobs
5. Idempotency keys for retry safety
