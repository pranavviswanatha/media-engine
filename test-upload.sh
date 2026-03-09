#!/bin/bash

# Test script to upload and process video through the media pipeline

VIDEO_FILE="${1:-rick_roll.mp4}"
GATEWAY_URL="${2:-http://localhost:8080}"

if [ ! -f "$VIDEO_FILE" ]; then
    echo "Error: File '$VIDEO_FILE' not found"
    exit 1
fi

echo "=== Step 1: Upload Video ==="
FILE_RESP=$(curl -s -F "video=@$VIDEO_FILE" "$GATEWAY_URL/api/v1/upload")
FILE_ID=$(echo "$FILE_RESP" | python3 -c "import sys,json; print(json.load(sys.stdin).get('file_id', 'ERROR'))")

if [ "$FILE_ID" == "ERROR" ]; then
    echo "Failed to upload video: $FILE_RESP"
    exit 1
fi
echo "Uploaded file_id: $FILE_ID"

echo ""
echo "=== Step 2: Submit Transcode Job ==="
JOB_RESP=$(curl -s -X POST "$GATEWAY_URL/api/v1/jobs" \
  -H "Content-Type: application/json" \
  -d "{\"type\": \"transcode\", \"input_video_id\": \"$FILE_ID\"}")
JOB_ID=$(echo "$JOB_RESP" | python3 -c "import sys,json; print(json.load(sys.stdin).get('job_id', 'ERROR'))")

if [ "$JOB_ID" == "ERROR" ]; then
    echo "Failed to submit job: $JOB_RESP"
    exit 1
fi
echo "Job ID: $JOB_ID"

echo ""
echo "=== Step 3: Processing (waiting for completion) ==="
while true; do
    sleep 3
    STATUS=$(curl -s "$GATEWAY_URL/api/v1/jobs/$JOB_ID")
    STATE=$(echo "$STATUS" | python3 -c "import sys,json; print(json.load(sys.stdin).get('status', 'N/A'))")
    
    if [ "$STATE" == "completed" ]; then
        echo "Job completed!"
        echo ""
        echo "=== Result ==="
        OUTPUT_URL=$(echo "$STATUS" | python3 -c "import sys,json; print(json.load(sys.stdin).get('output_url', 'N/A'))")
        OUTPUT_ID=$(echo "$STATUS" | python3 -c "import sys,json; print(json.load(sys.stdin).get('output_video_id', 'N/A'))")
        
        echo "Output file ID: $OUTPUT_ID"
        
        # Replace minio:9000 with localhost:9000 for local access
        LOCAL_URL=$(echo "$OUTPUT_URL" | sed 's/minio:9000/localhost:9000/')
        echo "Download URL (local): $LOCAL_URL"
        
        # Also show MinIO console URL
        echo ""
        echo "MinIO Console: http://localhost:9001"
        echo "Bucket: output-videos"
        echo "File: $OUTPUT_ID"
        break
    elif [ "$STATE" == "failed" ]; then
        echo "Job failed!"
        echo "$STATUS" | python3 -m json.tool
        break
    else
        echo "Status: $STATE (waiting...)"
    fi
done
