package httpserver

import (
	"net/http"
	"strings"
	"time"
)

func NewServer(addr string, handler http.Handler) *http.Server {
	serverAddr := strings.TrimSpace(addr)
	if serverAddr == "" {
		serverAddr = ":8080"
	}

	return &http.Server{
		Addr:              serverAddr,
		Handler:           LoggingMiddleware(handler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}
