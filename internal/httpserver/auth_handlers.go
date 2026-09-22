package httpserver

import (
	"errors"
	"net/http"

	"github.com/tdeshazo/interview-me/internal/users"
)

const maxAuthRequestBytes int64 = 1 << 16

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	Token string `json:"token"`
}

func (handler *apiHandler) handleLogin(writer http.ResponseWriter, request *http.Request) {
	if handler.userAuth == nil {
		writeError(writer, http.StatusServiceUnavailable, errors.New("user service unavailable"))
		return
	}

	request.Body = http.MaxBytesReader(writer, request.Body, maxAuthRequestBytes)
	defer request.Body.Close()

	var payload loginRequest
	if err := decodeJSON(request.Body, &payload); err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}

	token, err := handler.userAuth.Login(request.Context(), payload.Email, payload.Password)
	if err != nil {
		switch {
		case errors.Is(err, users.ErrInvalidCredentials):
			writeError(writer, http.StatusUnauthorized, err)
		case errors.Is(err, users.ErrEmailRequired),
			errors.Is(err, users.ErrPasswordRequired),
			errors.Is(err, users.ErrInvalidEmail):
			writeError(writer, http.StatusBadRequest, err)
		default:
			writeError(writer, http.StatusInternalServerError, errInternalServerError)
		}
		return
	}

	writeJSON(writer, http.StatusOK, loginResponse{Token: token})
}
