// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package domain provides product-neutral core domain errors, localization keys,
// and pure-Go mathematical models without transport or persistence dependencies.
package domain

import (
	"errors"
	"fmt"
	"maps"
)

var (
	// ErrNotFound indicates a requested domain resource does not exist.
	ErrNotFound = errors.New("not found")
	// ErrInvalidInput indicates malformed or out-of-range user or API input.
	ErrInvalidInput = errors.New("invalid input")
	// ErrConflict indicates a state or uniqueness conflict.
	ErrConflict = errors.New("conflict")
	// ErrPreconditionFailed indicates an optimistic concurrency ETag/If-Match mismatch (HTTP 412).
	ErrPreconditionFailed = errors.New("precondition failed")
	// ErrPathEscape indicates a path attempts to escape its workspace root jail.
	ErrPathEscape = errors.New("path escapes workspace root")
	// ErrSchemaValidation indicates a document failed canonical JSON Schema validation.
	ErrSchemaValidation = errors.New("schema validation failed")
	// ErrNotImplemented indicates a capability is intentionally not yet implemented.
	ErrNotImplemented = errors.New("not implemented")
)

// AppError represents a structured domain error carrying a machine code,
// human-readable English message, stable localization key, and wrapped cause.
type AppError struct {
	Code          string
	Message       string
	MessageKey    string
	MessageParams map[string]string
	Err           error
}

// Error implements the error interface.
func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		if e.Err != nil {
			return fmt.Sprintf("%s: %v", e.Message, e.Err)
		}
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Code
}

// Unwrap exposes the underlying sentinel or wrapped error for errors.Is / errors.As.
func (e *AppError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// NewAppError builds a new AppError with a defensive copy of params.
func NewAppError(code, message, messageKey string, params map[string]string, err error) *AppError {
	var copied map[string]string
	if len(params) > 0 {
		copied = make(map[string]string, len(params))
		maps.Copy(copied, params)
	}
	return &AppError{
		Code:          code,
		Message:       message,
		MessageKey:    messageKey,
		MessageParams: copied,
		Err:           err,
	}
}

// NotFoundError constructs a structured not-found AppError.
func NotFoundError(message string, params map[string]string) *AppError {
	return NewAppError("not_found", message, KeyErrorNotFound, params, ErrNotFound)
}

// InvalidInputError constructs a structured invalid-input AppError.
func InvalidInputError(message string, params map[string]string) *AppError {
	return NewAppError("invalid_input", message, KeyErrorInvalidInput, params, ErrInvalidInput)
}

// ConflictError constructs a structured conflict AppError.
func ConflictError(message string, params map[string]string) *AppError {
	return NewAppError("conflict", message, "", params, ErrConflict)
}

// PreconditionFailedError constructs a structured HTTP 412 optimistic concurrency AppError.
func PreconditionFailedError(message string, params map[string]string) *AppError {
	return NewAppError("precondition_failed", message, "", params, ErrPreconditionFailed)
}

// PathEscapeError constructs a structured workspace path-escape AppError.
func PathEscapeError(path string) *AppError {
	return NewAppError(
		"path_escape",
		fmt.Sprintf("path %q escapes workspace root", path),
		KeyErrorPathEscape,
		map[string]string{"path": path},
		ErrPathEscape,
	)
}

// SchemaValidationError constructs a structured schema-validation AppError.
func SchemaValidationError(message string, cause error) *AppError {
	err := ErrSchemaValidation
	if cause != nil {
		err = fmt.Errorf("%w: %w", ErrSchemaValidation, cause)
	}
	return NewAppError("schema_invalid", message, KeyErrorSchemaInvalid, nil, err)
}
