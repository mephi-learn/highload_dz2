// Package services определяет бизнес-логику и сервисы приложения.
package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go-microservice/models"

	"log" // Changed from 'strconv'

	"github.com/minio/minio-go/v7"
	"github.com/rs/xid"
)

var (
	ErrUserNotFound = errors.New("user not found")
)

// UserService предоставляет методы для работы с пользователями, используя MinIO в качестве хранилища.
type UserService struct {
	minioClient MinioClient // Использование интерфейса
	bucketName  string
}

// NewUserService создает новый экземпляр UserService.
func NewUserService(minioClient MinioClient, bucketName string) *UserService {
	return &UserService{
		minioClient: minioClient,
		bucketName:  bucketName,
	}
}

// Create создает нового пользователя и сохраняет его в MinIO.
// ID теперь генерируется как уникальная строка.
func (s *UserService) Create(user models.User) (models.User, error) { // Убрал r *http.Request, так как он не использовался
	// Генерация уникального ID
	id := xid.New().String()
	user.ID = id

	data, err := json.Marshal(user)
	if err != nil {
		return models.User{}, fmt.Errorf("failed to marshal user: %w", err)
	}

	_, err = s.minioClient.PutObject(context.Background(), s.bucketName, user.ID, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{})
	if err != nil {
		return models.User{}, fmt.Errorf("failed to put object to minio: %w", err)
	}

	return user, nil
}

// GetAll возвращает всех пользователей из MinIO.
func (s *UserService) GetAll() ([]models.User, error) {
	var users []models.User //nolint:prealloc
	ctx, cancel := context.WithCancel(context.Background())

	defer cancel()

	objectCh := s.minioClient.ListObjects(ctx, s.bucketName, minio.ListObjectsOptions{
		Recursive: true,
	})
	for object := range objectCh {
		if object.Err != nil {
			return nil, object.Err
		}

		obj, err := s.minioClient.GetObject(ctx, s.bucketName, object.Key, minio.GetObjectOptions{})
		if err != nil {
			log.Printf("Warning: Failed to get object '%s' from MinIO: %v", object.Key, err) // Логируем, но не прерываем
			continue                                                                         // Пропускаем объект, если не смогли его получить

		}

		var user models.User
		if err := json.NewDecoder(obj).Decode(&user); err != nil {
			log.Printf("Warning: Failed to decode user from object '%s': %v", object.Key, err) // Логируем, но не прерываем
			if err := obj.Close(); err != nil {
				log.Printf("Warning: Failed to close object in decoding branch: %v", err)
			}
			continue
		}

		if err := obj.Close(); err != nil {
			log.Printf("Warning: Failed to close object after successful read: %v", err)
		}

		users = append(users, user)
	}

	return users, nil
}

// GetByID возвращает пользователя по ID из MinIO.
func (s *UserService) GetByID(id string) (models.User, error) {
	obj, err := s.minioClient.GetObject(context.Background(), s.bucketName, id, minio.GetObjectOptions{})
	if err != nil {
		return models.User{}, fmt.Errorf("failed to get object from minio: %w", err)
	}

	defer func() {
		if err := obj.Close(); err != nil {
			log.Printf("Warning: Failed to close object in GetByID: %v", err)
		}
	}()

	var user models.User
	if err := json.NewDecoder(obj).Decode(&user); err != nil {
		return models.User{}, fmt.Errorf("failed to decode user from JSON: %w", err)
	}

	return user, nil
}

// Update обновляет данные пользователя в MinIO.
func (s *UserService) Update(userID string, updatedUser models.User) (models.User, error) {
	// Сначала проверяем, существует ли пользователь
	_, err := s.GetByID(userID)
	if err != nil {
		return models.User{}, err // Либо ErrUserNotFound, либо другая ошибка
	}

	updatedUser.ID = userID // Гарантируем, что ID не меняется
	data, err := json.Marshal(updatedUser)

	if err != nil {
		return models.User{}, fmt.Errorf("failed to marshal updated user: %w", err)
	}

	_, err = s.minioClient.PutObject(context.Background(), s.bucketName, updatedUser.ID, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{})
	if err != nil {
		return models.User{}, fmt.Errorf("failed to put updated user to minio: %w", err)
	}

	return updatedUser, nil
}

// Delete удаляет пользователя из MinIO.
func (s *UserService) Delete(userID string) error {
	// Minio RemoveObject не возвращает ошибку "объект не найден",
	// если объекта нет, поэтому проверяем существование заранее для возврата ErrUserNotFound
	_, err := s.GetByID(userID)
	if err != nil {
		return err // Либо ErrUserNotFound, либо другая ошибка
	}

	err = s.minioClient.RemoveObject(context.Background(), s.bucketName, userID, minio.RemoveObjectOptions{})
	if err != nil {
		return fmt.Errorf("failed to remove object from minio: %w", err)
	}

	return nil
}
