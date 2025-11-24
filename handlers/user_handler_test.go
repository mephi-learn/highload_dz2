package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"

	"go-microservice/handlers"
	"go-microservice/models"
	"go-microservice/services"
	"io"
	"net/http"
	"net/http/httptest"

	"sync"
	"testing"

	"github.com/gorilla/mux"
	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// MockMinioClient - мок-реализация интерфейса services.MinioClient для тестов обработчиков.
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

	// Вызов mock.Called для логирования и проверки аргументов
	args := m.Called(ctx, bucketName, objectName, opts)
	if args.Get(1) != nil { // Если есть ошибка, возвращаем ее
		return nil, args.Error(1)
	}

	// Если объект существует в нашем "хранилище", возвращаем его
	if data, ok := m.objects[objectName]; ok {
		return io.NopCloser(bytes.NewReader(data)), nil
	}
	// Если нет, возвращаем ошибку "NoSuchKey"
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

func setupTest(t *testing.T) (*mux.Router, *MockMinioClient) {
	t.Helper()
	mockMinioClient := NewMockMinioClient()

	// Ожидаем, что BucketExists и MakeBucket будут вызваны при инициализации MinIO (условно)
	// Для тестов обработчиков нам не нужно реально создавать бакет, просто мокируем вызовы
	mockMinioClient.On("BucketExists", mock.Anything, "users").Return(true, nil).Maybe()
	// MakeBucket не будет вызван, если BucketExists вернул true

	userService := services.NewUserService(mockMinioClient, "users")
	userHandler := handlers.NewUserHandler(userService)

	router := mux.NewRouter()
	userHandler.RegisterRoutes(router)
	return router, mockMinioClient
}

func TestCreateUser(t *testing.T) {
	t.Parallel()
	router, mockMinioClient := setupTest(t)
	defer mockMinioClient.AssertExpectations(t)

	newUser := models.User{Name: "Test User", Email: "test@example.com"}
	body, err := json.Marshal(newUser)
	if err != nil {
		t.Fatalf("Failed to marshal user: %v", err)
	}

	// Ожидаем вызов PutObject
	mockMinioClient.On("PutObject", mock.Anything, "users", mock.AnythingOfType("string"), mock.Anything, mock.AnythingOfType("int64"), mock.AnythingOfType("minio.PutObjectOptions")).Return(minio.UploadInfo{}, nil).Once()

	req, _ := http.NewRequestWithContext(context.Background(), "POST", "/api/users", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	responseRecorder := httptest.NewRecorder()

	router.ServeHTTP(responseRecorder, req)

	assert.Equal(t, http.StatusCreated, responseRecorder.Code)

	var createdUser models.User
	err = json.Unmarshal(responseRecorder.Body.Bytes(), &createdUser)
	require.NoError(t, err)
	assert.NotEmpty(t, createdUser.ID)
	assert.Equal(t, newUser.Name, createdUser.Name)
	assert.Equal(t, newUser.Email, createdUser.Email)
}

func TestGetAllUsers(t *testing.T) {
	t.Parallel()
	router, mockMinioClient := setupTest(t)
	defer mockMinioClient.AssertExpectations(t)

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

	// Добавляем объекты напрямую в мок-хранилище
	mockMinioClient.objects["id1"] = user1Data
	mockMinioClient.objects["id2"] = user2Data

	// Настройка ожиданий для ListObjects и GetObject
	mockMinioClient.On("ListObjects", mock.Anything, "users", mock.AnythingOfType("minio.ListObjectsOptions")).Return(nil) // nil означает, что канал будет заполнен из mockClient.objects
	mockMinioClient.On("GetObject", mock.Anything, "users", "id1", mock.AnythingOfType("minio.GetObjectOptions")).Return(io.NopCloser(bytes.NewReader(user1Data)), nil)
	mockMinioClient.On("GetObject", mock.Anything, "users", "id2", mock.AnythingOfType("minio.GetObjectOptions")).Return(io.NopCloser(bytes.NewReader(user2Data)), nil)

	req, _ := http.NewRequestWithContext(context.Background(), "GET", "/api/users", nil)
	responseRecorder := httptest.NewRecorder()

	router.ServeHTTP(responseRecorder, req)

	assert.Equal(t, http.StatusOK, responseRecorder.Code)

	var users []models.User
	err = json.Unmarshal(responseRecorder.Body.Bytes(), &users)
	require.NoError(t, err)
	assert.Len(t, users, 2)
	assert.Contains(t, users, user1)
	assert.Contains(t, users, user2)
}

func TestGetUser(t *testing.T) {
	t.Parallel()
	router, mockMinioClient := setupTest(t)
	defer mockMinioClient.AssertExpectations(t)

	user := models.User{ID: "test-id", Name: "Test User", Email: "test@example.com"}
	userData, err := json.Marshal(user)
	if err != nil {
		t.Fatalf("Failed to marshal user: %v", err)
	}
	mockMinioClient.objects["test-id"] = userData

	// Успешное получение
	mockMinioClient.On("GetObject", mock.Anything, "users", "test-id", mock.AnythingOfType("minio.GetObjectOptions")).Return(io.NopCloser(bytes.NewReader(userData)), nil).Once()

	req, _ := http.NewRequestWithContext(context.Background(), "GET", "/api/users/test-id", nil)
	responseRecorder := httptest.NewRecorder()

	router.ServeHTTP(responseRecorder, req)

	assert.Equal(t, http.StatusOK, responseRecorder.Code)
	var foundUser models.User
	err = json.Unmarshal(responseRecorder.Body.Bytes(), &foundUser)
	require.NoError(t, err)
	assert.Equal(t, user, foundUser)

	// Пользователь не найден
	mockMinioClient.On("GetObject", mock.Anything, "users", "non-existent-id", mock.AnythingOfType("minio.GetObjectOptions")).Return(nil, minio.ErrorResponse{Code: "NoSuchKey"}).Once()

	req, _ = http.NewRequestWithContext(context.Background(), "GET", "/api/users/non-existent-id", nil)
	responseRecorder2 := httptest.NewRecorder()
	router.ServeHTTP(responseRecorder2, req)
	assert.Equal(t, http.StatusNotFound, responseRecorder2.Code)
}

func TestUpdateUser(t *testing.T) {
	t.Parallel()
	router, mockMinioClient := setupTest(t)
	defer mockMinioClient.AssertExpectations(t)

	originalUser := models.User{ID: "update-id", Name: "Original Name", Email: "original@example.com"}
	updatedUserInfo := models.User{Name: "Updated Name", Email: "updated@example.com"} // Без ID, так как он берется из пути

	originalUserData, err := json.Marshal(originalUser)
	if err != nil {
		t.Fatalf("Failed to marshal original user: %v", err)
	}

	mockMinioClient.objects["update-id"] = originalUserData // Добавляем в хранилище мока

	// Ожидаем GetObject для проверки существования
	mockMinioClient.On("GetObject", mock.Anything, "users", "update-id", mock.AnythingOfType("minio.GetObjectOptions")).Return(io.NopCloser(bytes.NewReader(originalUserData)), nil).Once()
	// Ожидаем PutObject для обновления
	mockMinioClient.On("PutObject", mock.Anything, "users", "update-id", mock.Anything, mock.AnythingOfType("int64"), mock.AnythingOfType("minio.PutObjectOptions")).Return(minio.UploadInfo{}, nil).Once()

	body, err := json.Marshal(updatedUserInfo)
	if err != nil {
		t.Fatalf("Failed to marshal updated user info: %v", err)
	}
	req, _ := http.NewRequestWithContext(context.Background(), "PUT", "/api/users/update-id", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	responseRecorder := httptest.NewRecorder()

	router.ServeHTTP(responseRecorder, req)

	assert.Equal(t, http.StatusOK, responseRecorder.Code)

	var resultUser models.User
	err = json.Unmarshal(responseRecorder.Body.Bytes(), &resultUser)
	assert.NoError(t, err)
	assert.Equal(t, "update-id", resultUser.ID)
	assert.Equal(t, updatedUserInfo.Name, resultUser.Name)
	assert.Equal(t, updatedUserInfo.Email, resultUser.Email)

	// Тест на обновление несуществующего пользователя
	mockMinioClient.On("GetObject", mock.Anything, "users", "non-existent-id", mock.AnythingOfType("minio.GetObjectOptions")).Return(nil, minio.ErrorResponse{Code: "NoSuchKey"}).Once()

	req, _ = http.NewRequestWithContext(context.Background(), "PUT", "/api/users/non-existent-id", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	responseRecorder = httptest.NewRecorder()
	router.ServeHTTP(responseRecorder, req)
	assert.Equal(t, http.StatusNotFound, responseRecorder.Code)
}

func TestDeleteUser(t *testing.T) {
	t.Parallel()
	router, mockMinioClient := setupTest(t)
	defer mockMinioClient.AssertExpectations(t)

	userToDelete := models.User{ID: "delete-id", Name: "To Be Deleted", Email: "delete@example.com"}
	userData, err := json.Marshal(userToDelete)
	if err != nil {
		t.Fatalf("Failed to marshal user to delete: %v", err)
	}
	mockMinioClient.objects["delete-id"] = userData // Добавляем в хранилище мока

	// Ожидаем GetObject для проверки существования
	mockMinioClient.On("GetObject", mock.Anything, "users", "delete-id", mock.AnythingOfType("minio.GetObjectOptions")).Return(io.NopCloser(bytes.NewReader(userData)), nil).Once()
	// Ожидаем RemoveObject
	mockMinioClient.On("RemoveObject", mock.Anything, "users", "delete-id", mock.AnythingOfType("minio.RemoveObjectOptions")).Return(nil).Once()

	req, _ := http.NewRequestWithContext(context.Background(), "DELETE", "/api/users/delete-id", nil)
	responseRecorder := httptest.NewRecorder()

	router.ServeHTTP(responseRecorder, req)

	assert.Equal(t, http.StatusNoContent, responseRecorder.Code)
	assert.Empty(t, mockMinioClient.objects["delete-id"]) // Проверяем, что объект удален из мока

	// Тест на удаление несуществующего пользователя
	mockMinioClient.On("GetObject", mock.Anything, "users", "non-existent-id", mock.AnythingOfType("minio.GetObjectOptions")).Return(nil, minio.ErrorResponse{Code: "NoSuchKey"}).Once()

	req, _ = http.NewRequestWithContext(context.Background(), "DELETE", "/api/users/non-existent-id", nil)
	responseRecorder = httptest.NewRecorder()
	router.ServeHTTP(responseRecorder, req)
	assert.Equal(t, http.StatusNotFound, responseRecorder.Code)
}
