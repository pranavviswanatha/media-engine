package services

import (
	"context"
	"fmt"
	"mime/multipart"
	"time"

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

func (m *MinIOClient) InitializeBuckets(ctx context.Context) error {
	buckets := []string{BucketInputVideos, BucketSubtitles, BucketOutputVideos}

	for _, bucket := range buckets {
		exists, err := m.client.BucketExists(ctx, bucket)
		if err != nil {
			return fmt.Errorf("failed to check bucket %s: %w", bucket, err)
		}
		if !exists {
			err = m.client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{})
			if err != nil {
				return fmt.Errorf("failed to create bucket %s: %w", bucket, err)
			}
		}
	}
	return nil
}

func (m *MinIOClient) UploadFile(ctx context.Context, bucket string, fileID string, file *multipart.FileHeader) (string, error) {
	reader, err := file.Open()
	if err != nil {
		return "", fmt.Errorf("failed to open file: %w", err)
	}
	defer reader.Close()

	_, err = m.client.PutObject(ctx, bucket, fileID, reader, file.Size, minio.PutObjectOptions{
		ContentType: file.Header.Get("Content-Type"),
	})
	if err != nil {
		return "", fmt.Errorf("failed to upload file: %w", err)
	}

	return fileID, nil
}

func (m *MinIOClient) GetPresignedURL(ctx context.Context, bucket, objectName string, expiry time.Duration) (string, error) {
	url, err := m.client.PresignedGetObject(ctx, bucket, objectName, expiry, nil)
	if err != nil {
		return "", fmt.Errorf("failed to get presigned URL: %w", err)
	}
	return url.String(), nil
}

func (m *MinIOClient) GetPresignedUploadURL(ctx context.Context, bucket, objectName, contentType string, expiry time.Duration) (string, error) {
	url, err := m.client.PresignedPutObject(ctx, bucket, objectName, expiry)
	if err != nil {
		return "", fmt.Errorf("failed to get presigned upload URL: %w", err)
	}
	return url.String(), nil
}

func (m *MinIOClient) GetObjectPath(bucket, objectName string) string {
	return fmt.Sprintf("%s/%s", bucket, objectName)
}

func (m *MinIOClient) GetClient() *minio.Client {
	return m.client
}

func (m *MinIOClient) GetEndpoint() string {
	return m.endpoint
}

func (m *MinIOClient) GetCredentials() (string, string) {
	return m.accessKey, m.secretKey
}
