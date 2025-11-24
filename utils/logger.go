// Package utils предоставляет вспомогательные утилиты для логирования,
// конфигурации и других общих задач.
package utils

import (
	"log"
	"strconv"
)

// LogUserAction асинхронно логирует действие над пользователем.
// Для простоты, логирование происходит в стандартный вывод.
// В реальном приложении здесь мог бы быть вызов более сложной системы логирования.
func LogUserAction(action string, userID string) {
	go func() {
		log.Printf("AUDIT: Action='%s' on UserID=%s", action, userID)
	}()
}

// LogError асинхронно логирует ошибку.
func LogError(err error, details string) {
	go func() {
		log.Printf("ERROR: %s (type: %T), Details: %s", err.Error(), err, details)
	}()
}

// LogHTTPRequest асинхронно логирует HTTP запрос.
func LogHTTPRequest(method, uri, remoteAddr, userAgent string) {
	go func() {
		log.Printf(
			"INFO: Method=%s URI=%s RemoteAddr=%s UserAgent=%s",
			strconv.Quote(method),
			strconv.Quote(uri),
			strconv.Quote(remoteAddr),
			strconv.Quote(userAgent),
		)
	}()
}
