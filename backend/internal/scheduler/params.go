package scheduler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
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

type cloneVisitKey struct {
	ptr uintptr
	typ reflect.Type
}

// cloneParams returns a deep copy of src so JSON decoding or job execution cannot
// mutate shared slices, pointers, or maps captured by a JobConfig.Defaults closure.
func cloneParams[P any](src P) P {
	v := reflect.ValueOf(src)
	if !v.IsValid() {
		return src
	}
	cloned := cloneReflectValue(v, nil)
	return cloned.Interface().(P)
}

func cloneReflectValue(src reflect.Value, visited map[cloneVisitKey]reflect.Value) reflect.Value {
	if !src.IsValid() {
		return src
	}
	switch src.Kind() {
	case reflect.Pointer:
		if src.IsNil() {
			return reflect.Zero(src.Type())
		}
		if visited == nil {
			visited = make(map[cloneVisitKey]reflect.Value)
		}
		key := cloneVisitKey{ptr: src.Pointer(), typ: src.Type()}
		if existing, ok := visited[key]; ok {
			return existing
		}
		dst := reflect.New(src.Type().Elem())
		visited[key] = dst
		dst.Elem().Set(cloneReflectValue(src.Elem(), visited))
		return dst
	case reflect.Slice:
		if src.IsNil() {
			return reflect.Zero(src.Type())
		}
		// Allocate a fresh backing array with exact length so encoding/json cannot
		// overwrite elements of a shared default slice in-place.
		dst := reflect.MakeSlice(src.Type(), src.Len(), src.Len())
		for i := 0; i < src.Len(); i++ {
			dst.Index(i).Set(cloneReflectValue(src.Index(i), visited))
		}
		return dst
	case reflect.Map:
		if src.IsNil() {
			return reflect.Zero(src.Type())
		}
		if visited == nil {
			visited = make(map[cloneVisitKey]reflect.Value)
		}
		key := cloneVisitKey{ptr: src.Pointer(), typ: src.Type()}
		if existing, ok := visited[key]; ok {
			return existing
		}
		dst := reflect.MakeMapWithSize(src.Type(), src.Len())
		visited[key] = dst
		iter := src.MapRange()
		for iter.Next() {
			dst.SetMapIndex(
				cloneReflectValue(iter.Key(), visited),
				cloneReflectValue(iter.Value(), visited),
			)
		}
		return dst
	case reflect.Struct:
		dst := reflect.New(src.Type()).Elem()
		// Preserve unexported fields (e.g. time.Time internals) via shallow copy first,
		// then deep-clone all exported fields that encoding/json or callers may mutate.
		dst.Set(src)
		for i := 0; i < src.NumField(); i++ {
			field := dst.Field(i)
			if !field.CanSet() {
				continue
			}
			field.Set(cloneReflectValue(src.Field(i), visited))
		}
		return dst
	case reflect.Array:
		dst := reflect.New(src.Type()).Elem()
		for i := 0; i < src.Len(); i++ {
			dst.Index(i).Set(cloneReflectValue(src.Index(i), visited))
		}
		return dst
	case reflect.Interface:
		if src.IsNil() {
			return reflect.Zero(src.Type())
		}
		inner := cloneReflectValue(src.Elem(), visited)
		dst := reflect.New(src.Type()).Elem()
		dst.Set(inner)
		return dst
	default:
		return src
	}
}
