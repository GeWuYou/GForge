// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package jobs

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/GeWuYou/GForge/internal/store"
)

const interruptedByRestartReason = "interrupted by daemon restart"

func (r *Runner) reconcileOrphanedJobs() {
	if r.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), jobStoreOpTimeoutSec*time.Second)
	defer cancel()
	_, _ = r.store.FailOrphanedJobs(ctx, interruptedByRestartReason, time.Now().UTC())
}

func appendLogJSON(existingJSON, line string) string {
	var logs []string
	if strings.TrimSpace(existingJSON) != "" {
		_ = json.Unmarshal([]byte(existingJSON), &logs)
	}
	logs = append(logs, line)
	if len(logs) > maxJobLogLines {
		logs = logs[len(logs)-maxJobLogLines:]
	}
	raw, err := json.Marshal(logs)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func marshalScrubbedParams(params map[string]any) string {
	if len(params) == 0 {
		return ""
	}
	scrubbed := scrubParamsMap(params)
	raw, err := json.Marshal(scrubbed)
	if err != nil {
		return ""
	}
	return string(raw)
}

func scrubParamsMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if isSensitiveParamKey(k) {
			out[k] = "[REDACTED]"
			continue
		}
		out[k] = scrubParamValue(v)
	}
	return out
}

func scrubParamValue(v any) any {
	switch typed := v.(type) {
	case map[string]any:
		return scrubParamsMap(typed)
	case []any:
		cp := make([]any, len(typed))
		for i, item := range typed {
			cp[i] = scrubParamValue(item)
		}
		return cp
	default:
		return v
	}
}

func isSensitiveParamKey(key string) bool {
	upper := strings.ToUpper(strings.TrimSpace(key))
	if upper == "" {
		return false
	}
	for _, frag := range []string{
		"TOKEN", "SECRET", "PASSWORD", "PASSWD", "API_KEY", "APIKEY",
		"ACCESS_KEY", "PRIVATE_KEY", "CREDENTIAL", "AUTHORIZATION", "BEARER",
	} {
		if strings.Contains(upper, frag) {
			return true
		}
	}
	return false
}

func recordToJob(rec store.JobRecord) Job {
	var logs []string
	if strings.TrimSpace(rec.LogsJSON) != "" {
		_ = json.Unmarshal([]byte(rec.LogsJSON), &logs)
	}
	if logs == nil {
		logs = []string{}
	}
	var result any
	if strings.TrimSpace(rec.ResultJSON) != "" {
		_ = json.Unmarshal([]byte(rec.ResultJSON), &result)
	}
	var params map[string]any
	if strings.TrimSpace(rec.ParamsJSON) != "" {
		_ = json.Unmarshal([]byte(rec.ParamsJSON), &params)
	}
	return Job{
		ID:            rec.ID,
		WorkspaceSlug: rec.WorkspaceSlug,
		Kind:          rec.Kind,
		TargetID:      rec.TargetID,
		Params:        params,
		Status:        rec.Status,
		ProgressPct:   rec.ProgressPct,
		Message:       rec.Message,
		Result:        result,
		Error:         rec.Error,
		Logs:          logs,
		CreatedAt:     rec.CreatedAt,
		StartedAt:     rec.StartedAt,
		FinishedAt:    rec.FinishedAt,
	}
}
