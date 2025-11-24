package utils

import (
	"context"
	"fmt"
	"log"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// NewMinioClient создает и возвращает новый клиент MinIO.
func NewMinioClient(cfg *Config) *minio.Client {
	minioClient, err := minio.New(cfg.MinioEndpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.MinioAccessKey, cfg.MinioSecretKey, ""),
		Secure: cfg.MinioUseSSL,
		Region: "",
	})
	if err != nil {
		log.Fatalf("Failed to create MinIO client: %v", err)
	}

	// Проверяем, существует ли бакет, и создаем его, если нет.
	err = ensureBucketExists(minioClient, cfg.MinioBucket)
	if err != nil {
		log.Fatalf("Failed to ensure MinIO bucket exists: %v", err)
	}

	return minioClient
}

func ensureBucketExists(client *minio.Client, bucketName string) error {
	ctx := context.Background()
	exists, err := client.BucketExists(ctx, bucketName)
	if err != nil {
		return fmt.Errorf("failed to check if bucket exists: %w", err)
	}

	if !exists {
		log.Printf("Bucket '%s' not found. Creating it...", bucketName)
		err = client.MakeBucket(ctx, bucketName, minio.MakeBucketOptions{})
		if err != nil {
			return fmt.Errorf("failed to create minio bucket: %w", err)
		}

		log.Printf("Bucket '%s' created successfully.", bucketName)
	}
	return nil
}
