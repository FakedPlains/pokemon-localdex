package scheduler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const maxTriggerBodyBytes = 1 << 20 // 1 MiB

// DecodeParams unmarshals a raw JSON object string onto dst (typically a pointer to a struct
// pre-populated with default values). When raw is empty/whitespace, dst is left unchanged.
// Unknown fields, type mismatches, non-object JSON, and trailing tokens return an error.
func DecodeParams(raw string, dst any) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if trimmed[0] != '{' {
		return errors.New("params must be a JSON object")
	}

	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("decode params: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("decode params: unexpected trailing data")
	}
	return nil
}

// extractRawTriggerParams extracts an optional raw JSON object string from the HTTP request body
// (or ?params=<json> query parameter when the body is empty) and normalizes it as compact JSON.
func extractRawTriggerParams(r *http.Request) (string, error) {
	var raw string
	if r.Body != nil {
		body, err := io.ReadAll(io.LimitReader(r.Body, maxTriggerBodyBytes+1))
		if err != nil {
			return "", fmt.Errorf("read request body: %w", err)
		}
		if len(body) > maxTriggerBodyBytes {
			return "", fmt.Errorf("request body exceeds %d bytes limit", maxTriggerBodyBytes)
		}
		raw = strings.TrimSpace(string(body))
	}
	if raw == "" {
		raw = strings.TrimSpace(r.URL.Query().Get("params"))
	}
	if raw == "" {
		return "", nil
	}
	if raw[0] != '{' {
		return "", errors.New("params must be a JSON object")
	}

	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(raw)); err != nil {
		return "", fmt.Errorf("invalid JSON params: %w", err)
	}
	return compact.String(), nil
}
