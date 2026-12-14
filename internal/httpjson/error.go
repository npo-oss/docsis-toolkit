// Package httpjson defines the public diagnostic error format.
package httpjson

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/npo-oss/docsis-toolkit/internal/logging"
)

var codes = map[int]string{
	400: "invalid_request",
	403: "forbidden",
	404: "not_found",
	405: "method_not_allowed",
	413: "body_too_large",
	415: "unsupported_media_type",
	500: "internal_error",
	502: "device_error",
	503: "unavailable",
	504: "timeout",
}

func Error(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": codes[status], "message": message})
}

// Failure keeps transport and database details out of the public response.
func Failure(w http.ResponseWriter, status int, stage string, err error) {
	logging.Logger().Error(stage, slog.Any("err", err))
	Error(w, status, stage)
}
