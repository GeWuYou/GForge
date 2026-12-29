// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package store defines persistence port interfaces and domain-friendly record structs
// for local GForge daemon state.
package store

import (
	"context"
	"time"
)

// WorkspaceRecord represents a registered local game workspace in daemon storage.
type WorkspaceRecord struct {
	Slug         string
	Name         string
	Path         string
	Engine       string
	RegisteredAt time.Time
	UpdatedAt    time.Time
}

// DeliveryRecord represents a recorded agent or human delivery deep-link.
type DeliveryRecord struct {
	ID            string
	WorkspaceSlug string
	Domain        string
	TargetID      string
	Title         string
	Summary       string
	StudioURL     string
	ArtifactPaths []string
	CreatedAt     time.Time
}

// FeedbackRecord stores indexed human review feedback for a workspace palette.
type FeedbackRecord struct {
	WorkspaceSlug  string
	PaletteID      string
	Status         string
	Notes          string
	BiomeNotesJSON string
	UpdatedAt      time.Time
}

// AuditRunRecord records the outcome of a PAL001-PAL004 audit execution.
type AuditRunRecord struct {
	ID            string
	WorkspaceSlug string
	PaletteID     string
	Passed        bool
	PassCount     int
	FailCount     int
	ReportJSON    string
	CreatedAt     time.Time
}

// AssetFeedbackRecord stores indexed human review feedback for any asset domain.
type AssetFeedbackRecord struct {
	WorkspaceSlug string
	Domain        string
	TargetID      string
	Status        string
	Notes         string
	DetailJSON    string
	UpdatedAt     time.Time
}

// AssetAuditRunRecord records the outcome of an automated audit run for any asset domain.
type AssetAuditRunRecord struct {
	ID            string
	WorkspaceSlug string
	Domain        string
	TargetID      string
	Passed        bool
	PassCount     int
	FailCount     int
	ReportJSON    string
	CreatedAt     time.Time
}

// UpdateCacheRecord caches the latest GitHub Releases update check per channel.
type UpdateCacheRecord struct {
	Channel          string
	LatestVersion    string
	LatestTag        string
	ReleaseURL       string
	AssetName        string
	AssetSHA256      string
	ManifestVerified bool
	ReleaseNotes     string
	PublishedAt      *time.Time
	CheckedAt        time.Time
}

// ProjectCheckoutRecord binds a physical local checkout/worktree to a logical project ID.
type ProjectCheckoutRecord struct {
	ProjectID       string
	CheckoutID      string
	Label           string
	Path            string
	Branch          string
	IsActive        bool
	IsPrimary       bool
	ReviewStoreURI  string
	PreviewStoreURI string
	UpdatedAt       time.Time
}

// AuditCacheRecord caches domain gate results keyed by (project_id, domain, rel_asset_id, content_sha256).
type AuditCacheRecord struct {
	ProjectID     string
	Domain        string
	RelAssetID    string
	ContentSHA256 string
	Passed        bool
	PassCount     int
	FailCount     int
	SummaryJSON   string
	UpdatedAt     time.Time
}

// StagedBatchRecord records a candidate preview batch staged from any local or remote origin.
type StagedBatchRecord struct {
	ID           string
	ProjectID    string
	Domain       string
	Title        string
	Origin       string
	StoreURI     string
	ManifestJSON string
	CreatedAt    time.Time
}

// JobRecord persists an async background job execution and its logs/results.
type JobRecord struct {
	ID            string
	WorkspaceSlug string
	Kind          string
	TargetID      string
	ParamsJSON    string
	Status        string
	ProgressPct   int
	Message       string
	ResultJSON    string
	Error         string
	LogsJSON      string
	CreatedAt     time.Time
	StartedAt     *time.Time
	FinishedAt    *time.Time
}

// ReviewAnnotationRecord stores one typed spatial/timecode/frame/biome annotation on an asset review.
type ReviewAnnotationRecord struct {
	ID            string
	WorkspaceSlug string
	Domain        string
	TargetID      string
	Author        string
	Kind          string
	CoordsJSON    string
	RangeMsJSON   string
	Frame         *int
	Biome         string
	Body          string
	Resolved      bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ReviewReplyRecord stores one threaded reply attached to a ReviewAnnotationRecord.
type ReviewReplyRecord struct {
	ID           string
	AnnotationID string
	Author       string
	Body         string
	CreatedAt    time.Time
}

// AssetTagsRecord stores user-defined tags and optional collection membership for any asset.
type AssetTagsRecord struct {
	WorkspaceSlug string
	Domain        string
	TargetID      string
	Tags          []string
	Collection    string
	UpdatedAt     time.Time
}

// SpecSnapshotRecord stores a versioned JSON snapshot of a managed asset spec for history & rollback.
type SpecSnapshotRecord struct {
	ID            string
	WorkspaceSlug string
	Domain        string
	TargetID      string
	Version       int
	Label         string
	Author        string
	ContentSHA256 string
	PayloadJSON   string
	CreatedAt     time.Time
}

// Store defines the persistence contract for local GForge daemon state.
type Store interface {
	Ping(ctx context.Context) error
	Close() error
	CheckpointWAL(ctx context.Context) error

	UpsertWorkspace(ctx context.Context, rec WorkspaceRecord) (WorkspaceRecord, error)
	GetWorkspace(ctx context.Context, slug string) (WorkspaceRecord, error)
	GetWorkspaceByPath(ctx context.Context, path string) (WorkspaceRecord, error)
	ListWorkspaces(ctx context.Context) ([]WorkspaceRecord, error)
	DeleteWorkspace(ctx context.Context, slug string) error

	UpsertProjectCheckout(ctx context.Context, rec ProjectCheckoutRecord) (ProjectCheckoutRecord, error)
	ListProjectCheckouts(ctx context.Context, projectID string) ([]ProjectCheckoutRecord, error)
	ActivateProjectCheckout(ctx context.Context, projectID, checkoutID string) (ProjectCheckoutRecord, error)
	DeleteProjectCheckout(ctx context.Context, projectID, checkoutID string) error

	GetAuditCache(ctx context.Context, projectID, domainName, relAssetID, contentSHA256 string) (AuditCacheRecord, bool, error)
	PutAuditCache(ctx context.Context, rec AuditCacheRecord) error

	UpsertStagedBatch(ctx context.Context, rec StagedBatchRecord) (StagedBatchRecord, error)
	ListStagedBatches(ctx context.Context, projectID, domainName string, limit int) ([]StagedBatchRecord, error)
	ListStagedBatchesPage(ctx context.Context, projectID, domainName string, limit, offset int) ([]StagedBatchRecord, error)
	GetStagedBatch(ctx context.Context, id string) (StagedBatchRecord, error)

	CreateDelivery(ctx context.Context, rec DeliveryRecord) (DeliveryRecord, error)
	ListDeliveries(ctx context.Context, workspaceSlug string, limit int) ([]DeliveryRecord, error)

	UpsertFeedback(ctx context.Context, rec FeedbackRecord) (FeedbackRecord, error)
	GetFeedback(ctx context.Context, workspaceSlug, paletteID string) (FeedbackRecord, error)

	RecordAuditRun(ctx context.Context, rec AuditRunRecord) (AuditRunRecord, error)

	UpsertAssetFeedback(ctx context.Context, rec AssetFeedbackRecord) (AssetFeedbackRecord, error)
	GetAssetFeedback(ctx context.Context, workspaceSlug, domainName, targetID string) (AssetFeedbackRecord, error)
	ListAssetFeedback(ctx context.Context, workspaceSlug, domainName string, limit int) ([]AssetFeedbackRecord, error)
	DeleteAssetFeedback(ctx context.Context, workspaceSlug, domainName, targetID string) error

	RecordAssetAuditRun(ctx context.Context, rec AssetAuditRunRecord) (AssetAuditRunRecord, error)
	ListAssetAuditRuns(ctx context.Context, workspaceSlug, domainName, targetID string, limit int) ([]AssetAuditRunRecord, error)

	GetUpdateCache(ctx context.Context, channel string) (UpdateCacheRecord, error)
	SaveUpdateCache(ctx context.Context, rec UpdateCacheRecord) error

	CreateJob(ctx context.Context, rec JobRecord) (JobRecord, error)
	UpdateJob(ctx context.Context, rec JobRecord) (JobRecord, error)
	GetJob(ctx context.Context, id string) (JobRecord, error)
	ListJobs(ctx context.Context, workspaceSlug, status string, limit int) ([]JobRecord, error)
	FailOrphanedJobs(ctx context.Context, reason string, finishedAt time.Time) (int64, error)

	CreateReviewAnnotation(ctx context.Context, rec ReviewAnnotationRecord) (ReviewAnnotationRecord, error)
	ListReviewAnnotations(ctx context.Context, workspaceSlug, domainName, targetID string) ([]ReviewAnnotationRecord, error)
	GetReviewAnnotation(ctx context.Context, id string) (ReviewAnnotationRecord, error)
	ResolveReviewAnnotation(ctx context.Context, id string, resolved bool) (ReviewAnnotationRecord, error)
	RenameReviewAnnotationTarget(ctx context.Context, workspaceSlug, domainName, oldTargetID, newTargetID string) error
	DeleteReviewAnnotationsByTarget(ctx context.Context, workspaceSlug, domainName, targetID string) error
	CreateReviewReply(ctx context.Context, rec ReviewReplyRecord) (ReviewReplyRecord, error)
	ListReviewReplies(ctx context.Context, annotationID string) ([]ReviewReplyRecord, error)
	ListWorkspaceReviewReplies(ctx context.Context, workspaceSlug, domainName string) ([]ReviewReplyRecord, error)

	UpsertAssetTags(ctx context.Context, rec AssetTagsRecord) (AssetTagsRecord, error)
	GetAssetTags(ctx context.Context, workspaceSlug, domainName, targetID string) (AssetTagsRecord, bool, error)
	ListAssetTags(ctx context.Context, workspaceSlug, domainName, tag, collection string) ([]AssetTagsRecord, error)
	DeleteAssetTags(ctx context.Context, workspaceSlug, domainName, targetID string) error

	CreateSpecSnapshot(ctx context.Context, rec SpecSnapshotRecord) (SpecSnapshotRecord, error)
	GetSpecSnapshot(ctx context.Context, id string) (SpecSnapshotRecord, error)
	ListSpecSnapshots(ctx context.Context, workspaceSlug, domainName, targetID string, limit int) ([]SpecSnapshotRecord, error)
	RenameSpecSnapshotTarget(ctx context.Context, workspaceSlug, domainName, oldTargetID, newTargetID string) error
	DeleteSpecSnapshotsByTarget(ctx context.Context, workspaceSlug, domainName, targetID string) error
}
