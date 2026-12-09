package main

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"mission-control/internal/dashboard"
	"mission-control/internal/deliveryevidence"
)

func deliveryEvidencePath(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if len(value) > 4096 || strings.ContainsRune(value, 0) {
		return "", fmt.Errorf("invalid delivery evidence input path")
	}
	p, err := filepath.Abs(value)
	if err != nil || len(p) > 4096 {
		return "", fmt.Errorf("invalid delivery evidence input path")
	}
	return p, nil
}
func configuredDeliveryEvidencePathValid(value string) bool {
	return value == "" || len(value) <= 4096 && filepath.IsAbs(value) && filepath.Clean(value) == value && !strings.ContainsRune(value, 0)
}
func deliveryEvidenceHandler(next http.Handler, path string, authorities []string) http.Handler {
	return allowedHTTPAuthority(dashboard.WithDeliveryEvidenceReadOnly(next, func() deliveryevidence.View { return deliveryevidence.ReadView(path, time.Now()) }), authorities)
}
