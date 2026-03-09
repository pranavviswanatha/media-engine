package handlers

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/media-pipeline/gateway/models"
	"github.com/media-pipeline/gateway/services"
)

type UploadHandler struct {
	minioClient *services.MinIOClient
}

func NewUploadHandler(minioClient *services.MinIOClient) *UploadHandler {
	return &UploadHandler{minioClient: minioClient}
}

type PresignedUploadRequest struct {
	ContentType string `json:"content_type"`
	Filename    string `json:"filename,omitempty"`
}

type PresignedUploadResponse struct {
	FileID     string `json:"file_id"`
	UploadURL  string `json:"upload_url"`
	ExpirySecs int    `json:"expiry_secs"`
	Bucket     string `json:"bucket"`
}

func (h *UploadHandler) GetPresignedUploadURL(c *fiber.Ctx) error {
	bucketType := c.Params("type")

	var bucket string
	switch bucketType {
	case "video":
		bucket = services.BucketInputVideos
	case "subtitle":
		bucket = services.BucketSubtitles
	default:
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Invalid upload type. Use 'video' or 'subtitle'",
		})
	}

	var req PresignedUploadRequest
	if err := c.BodyParser(&req); err != nil {
		req.ContentType = "application/octet-stream"
	}

	fileID := uuid.New().String()
	expiry := 3600 // 1 hour

	uploadURL, err := h.minioClient.GetPresignedUploadURL(
		c.Context(),
		bucket,
		fileID,
		req.ContentType,
		time.Duration(expiry)*time.Second,
	)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to generate upload URL: " + err.Error(),
		})
	}

	return c.JSON(PresignedUploadResponse{
		FileID:     fileID,
		UploadURL:  uploadURL,
		ExpirySecs: expiry,
		Bucket:     bucket,
	})
}

func (h *UploadHandler) UploadVideo(c *fiber.Ctx) error {
	file, err := c.FormFile("video")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Failed to get video file: " + err.Error(),
		})
	}

	fileID := uuid.New().String()
	_, err = h.minioClient.UploadFile(c.Context(), services.BucketInputVideos, fileID, file)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to upload video: " + err.Error(),
		})
	}

	return c.JSON(models.UploadResponse{FileID: fileID})
}

func (h *UploadHandler) UploadSubtitle(c *fiber.Ctx) error {
	file, err := c.FormFile("subtitle")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Failed to get subtitle file: " + err.Error(),
		})
	}

	if file.Header.Get("Content-Type") != "application/x-subrip" &&
		file.Header.Get("Content-Type") != "text/plain" &&
		!isSRTFile(file.Filename) {
		return c.Status(fiber.StatusBadRequest).JSON(models.ErrorResponse{
			Error: "Only .srt subtitle files are supported",
		})
	}

	fileID := uuid.New().String()
	_, err = h.minioClient.UploadFile(c.Context(), services.BucketSubtitles, fileID, file)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to upload subtitle: " + err.Error(),
		})
	}

	return c.JSON(models.UploadResponse{FileID: fileID})
}

func isSRTFile(filename string) bool {
	return len(filename) > 4 && filename[len(filename)-4:] == ".srt"
}

func (h *UploadHandler) GetPresignedURL(c *fiber.Ctx) error {
	fileID := c.Params("id")
	bucket := c.Query("bucket", services.BucketOutputVideos)

	url, err := h.minioClient.GetPresignedURL(c.Context(), bucket, fileID, time.Hour)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: "Failed to generate URL: " + err.Error(),
		})
	}

	return c.JSON(fiber.Map{"url": url})
}

func (h *UploadHandler) DownloadFile(c *fiber.Ctx) error {
	fileID := c.Params("id")
	bucket := c.Query("bucket", services.BucketInputVideos)

	url, err := h.minioClient.GetPresignedURL(c.Context(), bucket, fileID, time.Minute)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(models.ErrorResponse{
			Error: fmt.Sprintf("Failed to get file: %v", err),
		})
	}

	return c.JSON(fiber.Map{"url": url})
}
