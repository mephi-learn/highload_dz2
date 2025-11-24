// Package models определяет структуры данных, используемые в приложении.
package models

// User представляет модель пользователя в системе.
type User struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}
