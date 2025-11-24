package main

import (
	"context"
	"embed"
	"io"
	"io/fs"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/minio/minio-go/v7"

	"go-microservice/handlers"
	"go-microservice/metrics"
	"go-microservice/services"
	"go-microservice/utils"
)

//go:embed static
var staticFiles embed.FS

// MinioClientWrapper оборачивает *minio.Client, чтобы он соответствовал интерфейсу services.MinioClient.
type MinioClientWrapper struct {
	*minio.Client
}

// GetObject реализует метод MinioClient для *minio.Client.
func (w *MinioClientWrapper) GetObject(
	ctx context.Context,
	bucketName, objectName string,
	opts minio.GetObjectOptions,
) (io.ReadCloser, error) {
	return w.Client.GetObject(ctx, bucketName, objectName, opts)
}

// PutObject реализует метод MinioClient для *minio.Client.
func (w *MinioClientWrapper) PutObject(
	ctx context.Context,
	bucketName, objectName string,
	reader io.Reader,
	objectSize int64,
	opts minio.PutObjectOptions,
) (minio.UploadInfo, error) {
	return w.Client.PutObject(ctx, bucketName, objectName, reader, objectSize, opts)
}

// RemoveObject реализует метод MinioClient для *minio.Client.
func (w *MinioClientWrapper) RemoveObject(
	ctx context.Context,
	bucketName, objectName string,
	opts minio.RemoveObjectOptions,
) error {
	return w.Client.RemoveObject(ctx, bucketName, objectName, opts)
}

// ListObjects реализует метод MinioClient для *minio.Client.
func (w *MinioClientWrapper) ListObjects(
	ctx context.Context,
	bucketName string,
	opts minio.ListObjectsOptions,
) <-chan minio.ObjectInfo {
	return w.Client.ListObjects(ctx, bucketName, opts)
}

// BucketExists реализует метод MinioClient для *minio.Client.
func (w *MinioClientWrapper) BucketExists(
	ctx context.Context,
	bucketName string,
) (bool, error) {
	return w.Client.BucketExists(ctx, bucketName)
}

// MakeBucket реализует метод MinioClient для *minio.Client.
func (w *MinioClientWrapper) MakeBucket(
	ctx context.Context,
	bucketName string,
	opts minio.MakeBucketOptions,
) error {
	return w.Client.MakeBucket(ctx, bucketName, opts)
}

func main() {
	// Загрузка конфигурации
	cfg := utils.LoadConfig()

	// Инициализация клиента MinIO
	rawMinioClient := utils.NewMinioClient(cfg)
	minioClient := &MinioClientWrapper{rawMinioClient} // Оборачиваем реальный клиент

	// Инициализация сервисов
	userService := services.NewUserService(minioClient, cfg.MinioBucket)

	// Инициализация обработчиков
	userHandler := handlers.NewUserHandler(userService)

	// Настройка роутера
	router := mux.NewRouter()

	// Регистрация эндпоинта для метрик Prometheus
	metrics.RegisterMetricsEndpoint(router)

	// Применяем middleware
	router.Use(utils.RateLimitMiddleware)
	router.Use(metrics.PrometheusMiddleware)
	router.Use(loggingMiddleware) // Добавляем логирование запросов

	// Health check
	router.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write([]byte("OK")); err != nil {
			log.Printf("Failed to write health check response: %v", err)
		}
	}).Methods(http.MethodGet)

	// Регистрация роутов для пользователей
	userHandler.RegisterRoutes(router)

	// Сервинг статической страницы
	staticFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatalf("Failed to create static file system: %v", err)
	}
	router.PathPrefix("/").Handler(http.FileServer(http.FS(staticFS)))

	// Create HTTP server with timeouts
	srv := &http.Server{
		Addr:         ":8080",
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Println("Starting server on :8080")
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("could not start server: %s\n", err)
	}
}

// loggingMiddleware логирует каждый входящий HTTP-запрос.
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		utils.LogHTTPRequest(r.Method, r.RequestURI, r.RemoteAddr, r.UserAgent())
		next.ServeHTTP(w, r)
	})
}
