package main

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"mission-control/internal/dashboard"
	"mission-control/internal/gelthealth"
)

func geltHealthPath(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if len(value) > 4096 || strings.ContainsRune(value, 0) {
		return "", fmt.Errorf("invalid Gelt health input path")
	}
	path, err := filepath.Abs(value)
	if err != nil || len(path) > 4096 {
		return "", fmt.Errorf("invalid Gelt health input path")
	}
	return path, nil
}

func configuredGeltHealthPathValid(value string) bool {
	return value == "" || len(value) <= 4096 && filepath.IsAbs(value) && filepath.Clean(value) == value && !strings.ContainsRune(value, 0)
}

func geltHealthHandler(next http.Handler, path string, authorities []string) http.Handler {
	return allowedHTTPAuthority(dashboard.WithGeltHealthReadOnly(next, func() gelthealth.View {
		return gelthealth.ReadView(path, time.Now())
	}), authorities)
}
