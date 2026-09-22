package httpserver

import (
	"errors"
	"net/http"
	"time"

	"github.com/tdeshazo/interview-me/internal/auth"
	"github.com/tdeshazo/interview-me/internal/users"
)

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type usersResponse struct {
	Items []userResponse `json:"items"`
}

func (handler *apiHandler) handleRegister(writer http.ResponseWriter, request *http.Request) {
	if handler.userAuth == nil {
		writeError(writer, http.StatusServiceUnavailable, errors.New("user service unavailable"))
		return
	}

	request.Body = http.MaxBytesReader(writer, request.Body, maxAuthRequestBytes)
	defer request.Body.Close()

	var payload registerRequest
	if err := decodeJSON(request.Body, &payload); err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}

	user, err := handler.userAuth.Register(request.Context(), payload.Email, payload.Password)
	if err != nil {
		switch {
		case errors.Is(err, users.ErrDuplicateEmail):
			writeError(writer, http.StatusConflict, err)
		case errors.Is(err, users.ErrEmailRequired),
			errors.Is(err, users.ErrPasswordRequired),
			errors.Is(err, users.ErrInvalidEmail),
			errors.Is(err, auth.ErrPasswordTooShort):
			writeError(writer, http.StatusBadRequest, err)
		default:
			writeError(writer, http.StatusInternalServerError, errInternalServerError)
		}
		return
	}

	writeJSON(writer, http.StatusCreated, userResponse{
		ID:        user.ID,
		Email:     user.Email,
		Role:      user.Role,
		CreatedAt: user.CreatedAt,
	})
}

func (handler *apiHandler) handleListUsers(writer http.ResponseWriter, request *http.Request) {
	if handler.userAuth == nil {
		writeError(writer, http.StatusServiceUnavailable, errors.New("user service unavailable"))
		return
	}

	list, err := handler.userAuth.ListUsers(request.Context())
	if err != nil {
		writeError(writer, http.StatusInternalServerError, errInternalServerError)
		return
	}

	items := make([]userResponse, 0, len(list))
	for _, user := range list {
		items = append(items, userResponse{
			ID:        user.ID,
			Email:     user.Email,
			Role:      user.Role,
			CreatedAt: user.CreatedAt,
		})
	}

	writeJSON(writer, http.StatusOK, usersResponse{Items: items})
}
