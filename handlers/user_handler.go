// Package handlers обрабатывает HTTP-запросы и ответы.
package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gorilla/mux"
	"github.com/minio/minio-go/v7"

	"go-microservice/models"
	"go-microservice/services"
	"go-microservice/utils"
)

const minioErrCodeNoSuchKey = "NoSuchKey"

// UserHandler обрабатывает HTTP-запросы, связанные с пользователями.
type UserHandler struct {
	service *services.UserService
}

// NewUserHandler создает новый экземпляр UserHandler.
func NewUserHandler(service *services.UserService) *UserHandler {
	return &UserHandler{service: service}
}

// RegisterRoutes регистрирует роуты для пользователя в `mux.Router`.
func (h *UserHandler) RegisterRoutes(router *mux.Router) {
	api := router.PathPrefix("/api/users").Subrouter()
	api.HandleFunc("", h.GetAllUsers).Methods(http.MethodGet)
	api.HandleFunc("", h.CreateUser).Methods(http.MethodPost)
	api.HandleFunc("/{id}", h.GetUser).Methods(http.MethodGet)
	api.HandleFunc("/{id}", h.UpdateUser).Methods(http.MethodPut)
	api.HandleFunc("/{id}", h.DeleteUser).Methods(http.MethodDelete)
}

func (h *UserHandler) CreateUser(responseWriter http.ResponseWriter, r *http.Request) {
	var user models.User
	if err := json.NewDecoder(r.Body).Decode(&user); err != nil {
		utils.LogError(err, "Failed to decode user from request body")
		http.Error(responseWriter, err.Error(), http.StatusBadRequest)
		return
	}

	savedUser, err := h.service.Create(user) // Обновлено
	if err != nil {
		utils.LogError(err, "Failed to create user")
		http.Error(responseWriter, err.Error(), http.StatusInternalServerError)
		return
	}

	utils.LogUserAction("CREATE", savedUser.ID)

	responseWriter.Header().Set("Content-Type", "application/json")
	responseWriter.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(responseWriter).Encode(savedUser); err != nil {
		utils.LogError(err, "Failed to encode user to response")
	}
}

func (h *UserHandler) GetAllUsers(w http.ResponseWriter, _ *http.Request) {
	users, err := h.service.GetAll()
	if err != nil {
		utils.LogError(err, "Failed to get all users")
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(users); err != nil {
		utils.LogError(err, "Failed to encode users to response")
	}
}

func (h *UserHandler) GetUser(responseWriter http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]

	user, err := h.service.GetByID(id)
	if err != nil {
		var minioErr minio.ErrorResponse
		if errors.As(err, &minioErr) && minioErr.Code == minioErrCodeNoSuchKey {
			http.Error(responseWriter, "user not found", http.StatusNotFound)
		} else {
			utils.LogError(err, "Failed to get user by ID")
			http.Error(responseWriter, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	responseWriter.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(responseWriter).Encode(user); err != nil {
		utils.LogError(err, "Failed to encode user to response")
	}
}

func (h *UserHandler) UpdateUser(responseWriter http.ResponseWriter, r *http.Request) {
	userID := mux.Vars(r)["id"]

	var user models.User
	if err := json.NewDecoder(r.Body).Decode(&user); err != nil {
		utils.LogError(err, "Failed to decode user on update")
		http.Error(responseWriter, err.Error(), http.StatusBadRequest)
		return
	}

	updatedUser, err := h.service.Update(userID, user)
	if err != nil {
		var minioErr minio.ErrorResponse
		if errors.As(err, &minioErr) && minioErr.Code == minioErrCodeNoSuchKey {
			http.Error(responseWriter, "user not found", http.StatusNotFound)
		} else {
			utils.LogError(err, "Failed to update user")
			http.Error(responseWriter, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	utils.LogUserAction("UPDATE", updatedUser.ID)
	responseWriter.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(responseWriter).Encode(updatedUser); err != nil {
		utils.LogError(err, "Failed to encode user to response")
	}
}

func (h *UserHandler) DeleteUser(responseWriter http.ResponseWriter, r *http.Request) {
	userID := mux.Vars(r)["id"]

	if err := h.service.Delete(userID); err != nil {
		var minioErr minio.ErrorResponse
		if errors.As(err, &minioErr) && minioErr.Code == minioErrCodeNoSuchKey {
			http.Error(responseWriter, "user not found", http.StatusNotFound)
		} else {
			utils.LogError(err, "Failed to delete user")
			http.Error(responseWriter, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	utils.LogUserAction("DELETE", userID)
	responseWriter.WriteHeader(http.StatusNoContent)
}
