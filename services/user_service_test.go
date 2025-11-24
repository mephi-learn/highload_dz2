package services_test

import (
	"bytes"
	"context"
	"encoding/json"

	"go-microservice/models"
	"go-microservice/services"
	"io"

	"sync"
	"testing"

	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MockMinioClient - мок-реализация интерфейса services.MinioClient
type MockMinioClient struct {
	mock.Mock
	objects map[string][]byte
	mu      sync.Mutex
}

func NewMockMinioClient() *MockMinioClient {
	return &MockMinioClient{
		objects: make(map[string][]byte),
	}
}

func (m *MockMinioClient) GetObject(ctx context.Context, bucketName, objectName string, opts minio.GetObjectOptions) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	args := m.Called(ctx, bucketName, objectName, opts)
	if args.Get(1) != nil {
		return nil, args.Error(1)
	}

	if data, ok := m.objects[objectName]; ok {
		return io.NopCloser(bytes.NewReader(data)), nil
	}
	return nil, minio.ErrorResponse{Code: "NoSuchKey"}
}

func (m *MockMinioClient) PutObject(ctx context.Context, bucketName, objectName string, reader io.Reader, objectSize int64, opts minio.PutObjectOptions) (minio.UploadInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	args := m.Called(ctx, bucketName, objectName, reader, objectSize, opts)
	if args.Get(1) != nil {
		return minio.UploadInfo{}, args.Error(1)
	}

	data, err := io.ReadAll(reader)
	if err != nil {
		return minio.UploadInfo{}, err
	}
	m.objects[objectName] = data
	return minio.UploadInfo{Key: objectName, Size: int64(len(data))}, nil
}

func (m *MockMinioClient) RemoveObject(ctx context.Context, bucketName, objectName string, opts minio.RemoveObjectOptions) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	args := m.Called(ctx, bucketName, objectName, opts)
	if args.Get(0) != nil {
		return args.Error(0)
	}

	delete(m.objects, objectName)
	return nil
}

func (m *MockMinioClient) ListObjects(ctx context.Context, bucketName string, opts minio.ListObjectsOptions) <-chan minio.ObjectInfo {
	m.mu.Lock()
	defer m.mu.Unlock()

	args := m.Called(ctx, bucketName, opts)
	if args.Get(0) != nil {
		ch := make(chan minio.ObjectInfo, 1)
		ch <- minio.ObjectInfo{Err: args.Error(0)}
		close(ch)
		return ch
	}

	ch := make(chan minio.ObjectInfo, len(m.objects))
	for key := range m.objects {
		ch <- minio.ObjectInfo{Key: key}
	}
	close(ch)
	return ch
}

func (m *MockMinioClient) BucketExists(ctx context.Context, bucketName string) (bool, error) {
	args := m.Called(ctx, bucketName)
	return args.Bool(0), args.Error(1)
}

func (m *MockMinioClient) MakeBucket(ctx context.Context, bucketName string, opts minio.MakeBucketOptions) error {
	args := m.Called(ctx, bucketName, opts)
	return args.Error(0)
}

func TestUserService_Create(t *testing.T) {
	t.Parallel()
	mockClient := NewMockMinioClient()
	userService := services.NewUserService(mockClient, "test-bucket")

	user := models.User{Name: "Test User", Email: "test@example.com"}

	// Ожидаем, что PutObject будет вызван
	mockClient.On("PutObject", mock.Anything, "test-bucket", mock.Anything, mock.Anything, mock.AnythingOfType("int64"), mock.AnythingOfType("minio.PutObjectOptions")).Return(minio.UploadInfo{}, nil).Once()

	createdUser, err := userService.Create(user)
	assert.NoError(t, err)
	assert.NotEmpty(t, createdUser.ID)
	assert.Equal(t, user.Name, createdUser.Name)
	assert.Equal(t, user.Email, createdUser.Email)

	mockClient.AssertExpectations(t) // Проверяем, что PutObject был вызван
}

func TestUserService_GetAll(t *testing.T) {
	t.Parallel()
	mockClient := NewMockMinioClient()
	userService := services.NewUserService(mockClient, "test-bucket")

	user1 := models.User{ID: "id1", Name: "User One", Email: "one@example.com"}
	user2 := models.User{ID: "id2", Name: "User Two", Email: "two@example.com"}

	user1Data, err := json.Marshal(user1)
	if err != nil {
		t.Fatalf("Failed to marshal user1: %v", err)
	}
	user2Data, err := json.Marshal(user2)
	if err != nil {
		t.Fatalf("Failed to marshal user2: %v", err)
	}

	// Добавляем объекты напрямую в мок
	mockClient.objects["id1"] = user1Data
	mockClient.objects["id2"] = user2Data

	// Настройка ожиданий для ListObjects и GetObject
	// ListObjects возвращает канал с ObjectInfo
	mockClient.On("ListObjects", mock.Anything, "test-bucket", mock.AnythingOfType("minio.ListObjectsOptions")).Return(nil).Once() // args.Error(0) = nil, т.е. без ошибки канала

	// GetObject будет вызван дважды для user1 и user2
	mockClient.On("GetObject", mock.Anything, "test-bucket", "id1", mock.AnythingOfType("minio.GetObjectOptions")).Return(io.NopCloser(bytes.NewReader(user1Data)), nil).Once()
	mockClient.On("GetObject", mock.Anything, "test-bucket", "id2", mock.AnythingOfType("minio.GetObjectOptions")).Return(io.NopCloser(bytes.NewReader(user2Data)), nil).Once()

	users, err := userService.GetAll()
	assert.NoError(t, err)
	assert.Len(t, users, 2)

	mockClient.AssertExpectations(t)
}

func TestUserService_GetByID(t *testing.T) {
	t.Parallel()
	mockClient := NewMockMinioClient()
	userService := services.NewUserService(mockClient, "test-bucket")

	user := models.User{ID: "test-id", Name: "Test User", Email: "test@example.com"}
	userData, err := json.Marshal(user)
	if err != nil {
		t.Fatalf("Failed to marshal user: %v", err)
	}
	mockClient.objects["test-id"] = userData

	// Успешное получение
	mockClient.On("GetObject", mock.Anything, "test-bucket", "test-id", mock.AnythingOfType("minio.GetObjectOptions")).Return(io.NopCloser(bytes.NewReader(userData)), nil).Once()

	foundUser, err := userService.GetByID("test-id")
	assert.NoError(t, err)
	assert.Equal(t, user, foundUser)

	// Пользователь не найден
	mockClient.On("GetObject", mock.Anything, "test-bucket", "non-existent-id", mock.AnythingOfType("minio.GetObjectOptions")).Return(nil, minio.ErrorResponse{Code: "NoSuchKey"}).Once()

	_, err = userService.GetByID("non-existent-id")
	assert.Error(t, err)
	var minioErr minio.ErrorResponse
	assert.ErrorAs(t, err, &minioErr)
	assert.Equal(t, "NoSuchKey", minioErr.Code)

	mockClient.AssertExpectations(t)
}

func TestUserService_Update(t *testing.T) {
	t.Parallel()
	mockClient := NewMockMinioClient()
	userService := services.NewUserService(mockClient, "test-bucket")

	originalUser := models.User{ID: "update-id", Name: "Original Name", Email: "original@example.com"}
	updatedUser := models.User{Name: "Updated Name", Email: "updated@example.com"}

	originalUserData, err := json.Marshal(originalUser)
	if err != nil {
		t.Fatalf("Failed to marshal original user: %v", err)
	}
	mockClient.objects["update-id"] = originalUserData

	// Ожидаем GetByID для проверки существования
	mockClient.On("GetObject", mock.Anything, "test-bucket", "update-id", mock.AnythingOfType("minio.GetObjectOptions")).Return(io.NopCloser(bytes.NewReader(originalUserData)), nil).Once()
	// Ожидаем PutObject для обновления
	mockClient.On("PutObject", mock.Anything, "test-bucket", "update-id", mock.Anything, mock.AnythingOfType("int64"), mock.AnythingOfType("minio.PutObjectOptions")).Return(minio.UploadInfo{}, nil).Once()

	resultUser, err := userService.Update("update-id", updatedUser)
	assert.NoError(t, err)
	assert.Equal(t, "update-id", resultUser.ID) // ID должен остаться прежним
	assert.Equal(t, "Updated Name", resultUser.Name)
	assert.Equal(t, "updated@example.com", resultUser.Email)

	mockClient.AssertExpectations(t)

	// Пользователь не найден
	mockClient.On("GetObject", mock.Anything, "test-bucket", "non-existent-id", mock.AnythingOfType("minio.GetObjectOptions")).Return(nil, minio.ErrorResponse{Code: "NoSuchKey"}).Once()

	_, err = userService.Update("non-existent-id", updatedUser)
	assert.Error(t, err)
	var minioErr minio.ErrorResponse
	assert.ErrorAs(t, err, &minioErr)
	assert.Equal(t, "NoSuchKey", minioErr.Code)

	mockClient.AssertExpectations(t)
}

func TestUserService_Delete(t *testing.T) {
	t.Parallel()
	mockClient := NewMockMinioClient()
	userService := services.NewUserService(mockClient, "test-bucket")

	userToDelete := models.User{ID: "delete-id", Name: "To Be Deleted", Email: "delete@example.com"}
	userData, err := json.Marshal(userToDelete)
	if err != nil {
		t.Fatalf("Failed to marshal user to delete: %v", err)
	}
	mockClient.objects["delete-id"] = userData

	// Ожидаем GetByID для проверки существования
	mockClient.On("GetObject", mock.Anything, "test-bucket", "delete-id", mock.AnythingOfType("minio.GetObjectOptions")).Return(io.NopCloser(bytes.NewReader(userData)), nil).Once()
	// Ожидаем RemoveObject для удаления
	mockClient.On("RemoveObject", mock.Anything, "test-bucket", "delete-id", mock.AnythingOfType("minio.RemoveObjectOptions")).Return(nil).Once()

	err = userService.Delete("delete-id")
	assert.NoError(t, err)
	assert.Empty(t, mockClient.objects["delete-id"]) // Проверяем, что объект удален из мока

	mockClient.AssertExpectations(t)

	// Попытка удалить несуществующего пользователя
	mockClient.On("GetObject", mock.Anything, "test-bucket", "non-existent-id", mock.AnythingOfType("minio.GetObjectOptions")).Return(nil, minio.ErrorResponse{Code: "NoSuchKey"}).Once()

	err = userService.Delete("non-existent-id")
	assert.Error(t, err)
	var minioErr minio.ErrorResponse
	assert.ErrorAs(t, err, &minioErr)
	assert.Equal(t, "NoSuchKey", minioErr.Code)

	mockClient.AssertExpectations(t)
}
