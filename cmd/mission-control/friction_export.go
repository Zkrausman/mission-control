package main

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const frictionExportLimit = 1000

func frictionCSVCell(s string) string {
	if len(s) > 0 && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// Export only the existing owner-visible projection, never the source record.
func writeFrictionExport(w http.ResponseWriter, format string, view frictionInboxView) {
	if view.State == "unavailable" {
		http.Error(w, "friction reports unavailable", http.StatusServiceUnavailable)
		return
	}
	if len(view.Reports) > frictionExportLimit {
		view.Reports = view.Reports[:frictionExportLimit]
		view.Count = len(view.Reports)
		view.HasMore = true
	}
	w.Header().Set("Content-Disposition", `attachment; filename="friction-reports.`+format+`"`)
	w.Header().Set("X-Friction-State", view.State)
	w.Header().Set("X-Friction-Has-More", strconv.FormatBool(view.HasMore))
	if format == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(view)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	out := csv.NewWriter(w)
	defer out.Flush()
	if err := out.Write([]string{"id", "created_at", "service", "status", "title", "intent", "details", "workaround", "disposition", "reference", "verified"}); err != nil {
		return
	}
	for _, r := range view.Reports {
		cells := []string{r.ID, r.CreatedAt.UTC().Format(time.RFC3339Nano), r.Service, r.Status, r.Title, r.Intent, r.Details, r.Workaround, r.Disposition, r.Reference, strconv.FormatBool(r.Verified)}
		for i, s := range cells {
			cells[i] = frictionCSVCell(s)
		}
		if err := out.Write(cells); err != nil {
			return
		}
	}
}
