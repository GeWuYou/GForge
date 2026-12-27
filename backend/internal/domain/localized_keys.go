// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package domain

// Stable localization message keys emitted by backend domain errors and color gates.
const (
	KeyErrorNotFound      = "error.not_found"
	KeyErrorInvalidInput  = "error.invalid_input"
	KeyErrorPathEscape    = "error.path_escape"
	KeyErrorSchemaInvalid = "error.schema_invalid"
	KeyGatePAL001         = "gate.pal001"
	KeyGatePAL002         = "gate.pal002"
	KeyGatePAL003         = "gate.pal003"
	KeyGatePAL004         = "gate.pal004"
)

var messageKeys = []string{
	KeyErrorNotFound,
	KeyErrorInvalidInput,
	KeyErrorPathEscape,
	KeyErrorSchemaInvalid,
	KeyGatePAL001,
	KeyGatePAL002,
	KeyGatePAL003,
	KeyGatePAL004,
}

// AllMessageKeys returns a defensive copy of all stable backend localization keys
// for i18n snapshot verification.
func AllMessageKeys() []string {
	out := make([]string, len(messageKeys))
	copy(out, messageKeys)
	return out
}
