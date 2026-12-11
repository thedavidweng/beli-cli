package output

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"time"

	clierr "github.com/thedavidweng/beli-cli/internal/errors"
)

const SchemaVersion = "2026-12-11"

type Metadata struct {
	Command       string   `json:"command"`
	DurationMS    int64    `json:"duration_ms"`
	SchemaVersion string   `json:"schema_version"`
	RequestID     string   `json:"request_id,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
}

type Envelope struct {
	OK   bool     `json:"ok"`
	Data any      `json:"data,omitempty"`
	Meta Metadata `json:"meta"`
}

type ErrorEnvelope struct {
	OK    bool          `json:"ok"`
	Error *clierr.Error `json:"error"`
	Meta  Metadata      `json:"meta"`
}

func NewRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "req-fallback"
	}
	return hex.EncodeToString(b[:])
}

func WriteSuccess(w io.Writer, pretty bool, command, requestID string, data any, started time.Time, warnings ...string) error {
	env := Envelope{
		OK:   true,
		Data: data,
		Meta: Metadata{
			Command:       command,
			DurationMS:    time.Since(started).Milliseconds(),
			SchemaVersion: SchemaVersion,
			RequestID:     requestID,
			Warnings:      warnings,
		},
	}
	return encodeJSON(w, pretty, env)
}

func WriteError(w io.Writer, pretty bool, command, requestID string, err *clierr.Error, started time.Time) error {
	env := ErrorEnvelope{
		OK:    false,
		Error: err,
		Meta: Metadata{
			Command:       command,
			DurationMS:    time.Since(started).Milliseconds(),
			SchemaVersion: SchemaVersion,
			RequestID:     requestID,
		},
	}
	return encodeJSON(w, pretty, env)
}

func encodeJSON(w io.Writer, pretty bool, v any) error {
	enc := json.NewEncoder(w)
	if pretty {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(v)
}
