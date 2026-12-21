package main

import (
	"net/http"
	"time"

	"mission-control/internal/dashboard"
	"mission-control/internal/geltfleet"
)

func geltFleetHandler(next http.Handler, path string, authorities []string) http.Handler {
	return allowedHTTPAuthority(dashboard.WithGeltFleet(next, func() geltfleet.View {
		return geltfleet.Read(path, time.Now())
	}), authorities)
}
