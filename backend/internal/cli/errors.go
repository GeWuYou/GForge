// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

// Deterministic CLI non-zero exit codes mapped from domain errors, remote HTTP statuses, and audit gates.
const (
	ExitCodeGeneric      = 1
	ExitCodeGateFailed   = 2
	ExitCodeInvalidInput = 3
	ExitCodeNotFound     = 4
	ExitCodeConflict     = 5
	ExitCodeAuth         = 6
)

// StructuredError is the canonical machine-readable error envelope emitted in CLI --json mode.
type StructuredError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"httpStatus"`
}

// HasJSONFlag reports whether --json (global or subcommand-level) is enabled in raw CLI arguments.
func HasJSONFlag(args []string) bool {
	enabled := false
	for _, arg := range args {
		if arg == "--" {
			break
		}
		switch {
		case arg == "--json" || arg == "-json":
			enabled = true
		case strings.HasPrefix(arg, "--json="):
			if v, err := strconv.ParseBool(strings.TrimPrefix(arg, "--json=")); err == nil {
				enabled = v
			}
		case strings.HasPrefix(arg, "-json="):
			if v, err := strconv.ParseBool(strings.TrimPrefix(arg, "-json=")); err == nil {
				enabled = v
			}
		}
	}
	return enabled
}

// WriteError emits err to w as structured JSON ({code, message, httpStatus}) when jsonOut is true,
// or as a human-readable line otherwise, and returns the deterministic non-zero exit code.
func WriteError(w io.Writer, err error, jsonOut bool) int {
	if err == nil {
		return 0
	}
	se, exitCode := ClassifyError(err)
	if jsonOut {
		_ = writeJSON(w, se)
		return exitCode
	}
	_, _ = fmt.Fprintf(w, "gforge: %v\n", err)
	return exitCode
}

// ClassifyError maps any CLI/domain/remote error into a canonical StructuredError and process exit code.
func ClassifyError(err error) (StructuredError, int) {
	if err == nil {
		return StructuredError{}, 0
	}
	var exitErr *ExitCodeError
	if errors.As(err, &exitErr) {
		return classifyExitCodeError(exitErr)
	}
	var remoteErr *RemoteAPIError
	if errors.As(err, &remoteErr) {
		return classifyRemoteAPIError(remoteErr)
	}
	return classifyLocalError(err)
}

func classifyExitCodeError(exitErr *ExitCodeError) (StructuredError, int) {
	code := exitErr.Code
	if code <= 0 {
		code = ExitCodeGeneric
	}
	if exitErr.Err != nil {
		var remoteErr *RemoteAPIError
		if errors.As(exitErr.Err, &remoteErr) {
			se, _ := classifyRemoteAPIError(remoteErr)
			return se, code
		}
		var appErr *domain.AppError
		if errors.As(exitErr.Err, &appErr) {
			se, _ := classifyLocalError(exitErr.Err)
			return se, code
		}
	}
	if code == ExitCodeGateFailed {
		return StructuredError{
			Code:       "gate_failed",
			Message:    exitErr.Error(),
			HTTPStatus: http.StatusUnprocessableEntity,
		}, code
	}
	return StructuredError{
		Code:       "command_failed",
		Message:    exitErr.Error(),
		HTTPStatus: http.StatusInternalServerError,
	}, code
}

func classifyRemoteAPIError(rErr *RemoteAPIError) (StructuredError, int) {
	status := rErr.HTTPStatus
	if status <= 0 {
		status = http.StatusBadGateway
	}
	errCode := strings.TrimSpace(rErr.Code)
	if errCode == "" {
		errCode = defaultErrorCodeForHTTPStatus(status)
	}
	msg := strings.TrimSpace(rErr.Message)
	if msg == "" {
		msg = rErr.Error()
	}
	return StructuredError{
		Code:       errCode,
		Message:    msg,
		HTTPStatus: status,
	}, exitCodeForHTTPStatus(status)
}

func classifyLocalError(err error) (StructuredError, int) {
	errCode, msg := extractAppErrorCodeAndMessage(err)

	switch {
	case errCode == "unauthorized":
		return StructuredError{Code: errCode, Message: msg, HTTPStatus: http.StatusUnauthorized}, ExitCodeAuth
	case errCode == "forbidden" || errCode == "forbidden_origin" || errCode == "forbidden_host":
		return StructuredError{Code: errCode, Message: msg, HTTPStatus: http.StatusForbidden}, ExitCodeAuth
	case errors.Is(err, domain.ErrPathEscape):
		return StructuredError{Code: defaultString(errCode, "path_escape"), Message: msg, HTTPStatus: http.StatusBadRequest}, ExitCodeInvalidInput
	case errors.Is(err, domain.ErrSchemaValidation):
		return StructuredError{Code: defaultString(errCode, "schema_invalid"), Message: msg, HTTPStatus: http.StatusBadRequest}, ExitCodeInvalidInput
	case errors.Is(err, domain.ErrInvalidInput) || isCLIInvalidInputError(err):
		return StructuredError{Code: defaultString(errCode, "invalid_input"), Message: msg, HTTPStatus: http.StatusBadRequest}, ExitCodeInvalidInput
	case errors.Is(err, domain.ErrNotFound) || errors.Is(err, os.ErrNotExist) || errors.Is(err, sql.ErrNoRows):
		return StructuredError{Code: defaultString(errCode, "not_found"), Message: msg, HTTPStatus: http.StatusNotFound}, ExitCodeNotFound
	case errors.Is(err, domain.ErrConflict):
		return StructuredError{Code: defaultString(errCode, "conflict"), Message: msg, HTTPStatus: http.StatusConflict}, ExitCodeConflict
	case errors.Is(err, context.DeadlineExceeded):
		return StructuredError{Code: defaultString(errCode, "timeout"), Message: msg, HTTPStatus: http.StatusGatewayTimeout}, ExitCodeGeneric
	case errors.Is(err, domain.ErrNotImplemented):
		return StructuredError{Code: defaultString(errCode, "not_implemented"), Message: msg, HTTPStatus: http.StatusNotImplemented}, ExitCodeGeneric
	default:
		return StructuredError{
			Code:       defaultString(errCode, "internal_error"),
			Message:    msg,
			HTTPStatus: http.StatusInternalServerError,
		}, ExitCodeGeneric
	}
}

func extractAppErrorCodeAndMessage(err error) (string, string) {
	var appErr *domain.AppError
	if errors.As(err, &appErr) {
		msg := strings.TrimSpace(appErr.Message)
		if errors.Is(err, domain.ErrSchemaValidation) || msg == "" {
			msg = appErr.Error()
		}
		return strings.TrimSpace(appErr.Code), msg
	}
	return "", err.Error()
}

func isCLIInvalidInputError(err error) bool {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &syntaxErr) || errors.As(err, &typeErr) {
		return true
	}
	msg := err.Error()
	for _, needle := range []string{
		"flag provided but not defined",
		"flag needs an argument",
		"invalid boolean value",
		"invalid value",
		"requires a value",
		"requires a subcommand",
		"requires <",
		"requires one or more",
		"unsupported --",
		"unknown command ",
		"subcommand ",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

func exitCodeForHTTPStatus(status int) int {
	switch status {
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		return ExitCodeInvalidInput
	case http.StatusNotFound:
		return ExitCodeNotFound
	case http.StatusConflict:
		return ExitCodeConflict
	case http.StatusUnauthorized, http.StatusForbidden:
		return ExitCodeAuth
	default:
		return ExitCodeGeneric
	}
}

func defaultErrorCodeForHTTPStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "invalid_input"
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusConflict:
		return "conflict"
	case http.StatusRequestEntityTooLarge:
		return "payload_too_large"
	case http.StatusUnprocessableEntity:
		return "unprocessable_entity"
	case http.StatusTooManyRequests:
		return "rate_limited"
	case http.StatusServiceUnavailable:
		return "service_busy"
	case http.StatusGatewayTimeout:
		return "timeout"
	default:
		if status >= http.StatusInternalServerError {
			return "internal_error"
		}
		return "remote_error"
	}
}

func defaultString(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}
