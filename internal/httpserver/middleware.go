package httpserver

import (
	"errors"
	"net/http"
	"strings"

	"github.com/tdeshazo/interview-me/internal/users"
)

var (
	errAuthorizationHeaderRequired = errors.New("authorization header required")
	errAuthorizationHeaderInvalid  = errors.New("authorization header must use Bearer token")
	errAdminRoleRequired           = errors.New("admin role required")
	errInternalServerError         = errors.New("internal server error")
)

func (handler *apiHandler) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if handler.tokenVerifier == nil {
			writeError(writer, http.StatusServiceUnavailable, errors.New("token verifier unavailable"))
			return
		}

		token, err := bearerToken(request.Header.Get("Authorization"))
		if err != nil {
			writeError(writer, http.StatusUnauthorized, err)
			return
		}

		claims, err := handler.tokenVerifier.VerifyToken(token)
		if err != nil {
			writeError(writer, http.StatusUnauthorized, err)
			return
		}

		if claims.Role != users.RoleAdmin {
			writeError(writer, http.StatusForbidden, errAdminRoleRequired)
			return
		}

		next.ServeHTTP(writer, request)
	})
}

func bearerToken(header string) (string, error) {
	fields := strings.Fields(strings.TrimSpace(header))
	if len(fields) == 0 {
		return "", errAuthorizationHeaderRequired
	}

	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return "", errAuthorizationHeaderInvalid
	}

	return fields[1], nil
}
