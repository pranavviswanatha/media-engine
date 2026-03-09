#!/bin/bash

# Test script for all 3 media pipeline operations
# Usage: ./test-all-operations.sh [video-file]

VIDEO_FILE="${1:-rick_roll.mp4}"
GATEWAY_URL="${2:-http://localhost:8080}"

if [ ! -f "$VIDEO_FILE" ]; then
    echo "Error: File '$VIDEO_FILE' not found"
    exit 1
fi

echo "========================================"
echo "Media Pipeline - All Operations Test"
echo "========================================"
echo ""

# Step 1: Upload Video
echo "=== Step 1: Upload Video ==="
FILE_RESP=$(curl -s -F "video=@$VIDEO_FILE" "$GATEWAY_URL/api/v1/upload")
FILE_ID=$(echo "$FILE_RESP" | python3 -c "import sys,json; print(json.load(sys.stdin).get('file_id', 'ERROR'))")

if [ "$FILE_ID" == "ERROR" ]; then
    echo "Failed to upload video: $FILE_RESP"
    exit 1
fi
echo "Uploaded video file_id: $FILE_ID"

# Step 2: Upload Subtitle
echo ""
echo "=== Step 2: Upload Subtitle ==="
SUB_RESP=$(curl -s -F "subtitle=@sample.srt" "$GATEWAY_URL/api/v1/subtitles")
SUB_ID=$(echo "$SUB_RESP" | python3 -c "import sys,json; print(json.load(sys.stdin).get('file_id', 'ERROR'))")

if [ "$SUB_ID" == "ERROR" ]; then
    echo "Failed to upload subtitle: $SUB_RESP"
    exit 1
fi
echo "Uploaded subtitle file_id: $SUB_ID"

# Function to wait for job completion
wait_for_job() {
    local job_id=$1
    local max_attempts=60
    local attempt=0
    
    while [ $attempt -lt $max_attempts ]; do
        sleep 2
        STATUS=$(curl -s "$GATEWAY_URL/api/v1/jobs/$job_id")
        STATE=$(echo "$STATUS" | python3 -c "import sys,json; print(json.load(sys.stdin).get('status', 'N/A'))")
        
        if [ "$STATE" == "completed" ]; then
            OUTPUT_ID=$(echo "$STATUS" | python3 -c "import sys,json; print(json.load(sys.stdin).get('output_video_id', 'N/A'))")
            OUTPUT_URL=$(echo "$STATUS" | python3 -c "import sys,json; print(json.load(sys.stdin).get('output_url', 'N/A'))")
            echo "✅ COMPLETED"
            echo "   Output: $OUTPUT_ID"
            return 0
        elif [ "$STATE" == "failed" ]; then
            echo "❌ FAILED"
            echo "$STATUS" | python3 -m json.tool
            return 1
        else
            echo "   Status: $STATE..."
        fi
        attempt=$((attempt + 1))
    done
    echo "❌ TIMEOUT"
    return 1
}

echo ""
echo "========================================"
echo "Running All 3 Operations in Parallel"
echo "========================================"

# Operation 1: Transcode
echo ""
echo ">>> Operation 1: TRANSCODE (480p) <<<"
JOB1_RESP=$(curl -s -X POST "$GATEWAY_URL/api/v1/jobs" \
  -H "Content-Type: application/json" \
  -d "{\"type\": \"transcode\", \"input_video_id\": \"$FILE_ID\"}")
JOB1_ID=$(echo "$JOB1_RESP" | python3 -c "import sys,json; print(json.load(sys.stdin).get('job_id', 'ERROR'))")
echo "Job ID: $JOB1_ID"
wait_for_job "$JOB1_ID" &

# Operation 2: Extract Audio
echo ""
echo ">>> Operation 2: EXTRACT AUDIO (MP3) <<<"
JOB2_RESP=$(curl -s -X POST "$GATEWAY_URL/api/v1/jobs" \
  -H "Content-Type: application/json" \
  -d "{\"type\": \"extract\", \"input_video_id\": \"$FILE_ID\"}")
JOB2_ID=$(echo "$JOB2_RESP" | python3 -c "import sys,json; print(json.load(sys.stdin).get('job_id', 'ERROR'))")
echo "Job ID: $JOB2_ID"
wait_for_job "$JOB2_ID" &

# Operation 3: Overlay (Burn Subtitles)
echo ""
echo ">>> Operation 3: OVERLAY (Burn Subtitles) <<<"
JOB3_RESP=$(curl -s -X POST "$GATEWAY_URL/api/v1/jobs" \
  -H "Content-Type: application/json" \
  -d "{\"type\": \"overlay\", \"input_video_id\": \"$FILE_ID\", \"subtitle_id\": \"$SUB_ID\"}")
JOB3_ID=$(echo "$JOB3_RESP" | python3 -c "import sys,json; print(json.load(sys.stdin).get('job_id', 'ERROR'))")
echo "Job ID: $JOB3_ID"
wait_for_job "$JOB3_ID" &

# Wait for all jobs to complete
echo ""
echo "Waiting for all jobs to complete..."
wait

echo ""
echo "========================================"
echo "All Operations Complete!"
echo "========================================"
echo ""
echo "Results:"
echo "--------"
echo "Transcode: $JOB1_ID"
echo "Extract:   $JOB2_ID"
echo "Overlay:   $JOB3_ID"
echo ""
echo "Check status anytime:"
echo "  curl $GATEWAY_URL/api/v1/jobs/[job-id]"
echo ""
echo "View in MinIO Console: http://localhost:9001"
echo "  - input-videos bucket: $FILE_ID"
echo "  - subtitles bucket: $SUB_ID"
echo "  - output-videos bucket: transcode/extract/overlay outputs"
