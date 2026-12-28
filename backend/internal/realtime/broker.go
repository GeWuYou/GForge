// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

// Package realtime provides a coalescing SSE topic broker and hybrid workspace file watcher.
package realtime

import (
	"errors"
	"slices"
	"sync"
	"time"
)

// Topic identifies a Studio UI domain invalidated over Server-Sent Events.
type Topic string

// Supported SSE invalidation topics.
const (
	TopicWorkspace Topic = "workspace"
	TopicPalette   Topic = "palette"
	TopicUIChrome  Topic = "uichrome"
	TopicSprite    Topic = "sprite"
	TopicAudio     Topic = "audio"
	TopicPortrait  Topic = "portrait"
	TopicMediaQA   Topic = "mediaqa"
	TopicDelivery  Topic = "delivery"
	TopicDoctor    Topic = "doctor"
	TopicPlugins   Topic = "plugins"
	TopicUpdate    Topic = "update"
)

// ScopedScope identifies an optional workspace/project/checkout/domain/target invalidation scope.
type ScopedScope struct {
	WorkspaceSlug string `json:"workspaceSlug,omitempty"`
	ProjectID     string `json:"projectId,omitempty"`
	CheckoutID    string `json:"checkoutId,omitempty"`
	Domain        string `json:"domain,omitempty"`
	TargetID      string `json:"targetId,omitempty"`
}

// InvalidationBatch represents one coalesced SSE invalidation delivery.
type InvalidationBatch struct {
	Topics []Topic       `json:"topics"`
	Scopes []ScopedScope `json:"scopes,omitempty"`
}

const (
	defaultMaxSubscribers = 128
	defaultCoalesceWindow = 120 * time.Millisecond
)

var (
	// ErrCapacityExceeded is returned when the broker reaches its concurrent subscriber cap.
	ErrCapacityExceeded = errors.New("realtime stream capacity exceeded")
	// ErrBrokerClosed is returned when subscribing to a closed broker.
	ErrBrokerClosed = errors.New("realtime broker closed")
)

var allTopics = []Topic{
	TopicWorkspace,
	TopicPalette,
	TopicUIChrome,
	TopicSprite,
	TopicAudio,
	TopicPortrait,
	TopicMediaQA,
	TopicDelivery,
	TopicDoctor,
	TopicPlugins,
	TopicUpdate,
}

// AllTopics returns all valid SSE invalidation topics in deterministic order.
func AllTopics() []Topic {
	out := make([]Topic, len(allTopics))
	copy(out, allTopics)
	return out
}

// Option configures a Broker instance.
type Option func(*Broker)

// WithMaxSubscribers overrides the maximum concurrent SSE subscribers.
func WithMaxSubscribers(limit int) Option {
	return func(b *Broker) {
		if limit > 0 {
			b.maxSubscribers = limit
		}
	}
}

// WithCoalesceWindow overrides the per-subscriber invalidation coalescing window.
func WithCoalesceWindow(window time.Duration) Option {
	return func(b *Broker) {
		if window >= 0 {
			b.coalesceWindow = window
		}
	}
}

// Subscriber receives coalesced, filtered topic invalidation batches.
type Subscriber struct {
	allowed        map[Topic]bool
	coalesceWindow time.Duration
	ch             chan []Topic
	batchCh        chan InvalidationBatch

	mu     sync.Mutex
	dirty  map[Topic]bool
	scopes map[ScopedScope]struct{}
	timer  *time.Timer
	closed bool
}

// Events returns the legacy topic-slice channel delivering sorted topic invalidation batches.
func (s *Subscriber) Events() <-chan []Topic {
	return s.ch
}

// Batches returns the scoped invalidation channel delivering topics + optional workspace/domain scopes.
func (s *Subscriber) Batches() <-chan InvalidationBatch {
	return s.batchCh
}

func (s *Subscriber) enqueue(topics []Topic, scope *ScopedScope) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	matched := false
	for _, t := range topics {
		if s.allowed[t] {
			s.dirty[t] = true
			matched = true
		}
	}
	if !matched {
		return
	}
	if scope != nil && (*scope != ScopedScope{}) {
		s.scopes[*scope] = struct{}{}
	}
	if s.coalesceWindow == 0 {
		s.flushLocked()
		return
	}
	if s.timer == nil {
		s.timer = time.AfterFunc(s.coalesceWindow, s.flush)
	}
}

func (s *Subscriber) flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flushLocked()
}

func (s *Subscriber) flushLocked() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if s.closed || len(s.dirty) == 0 {
		return
	}
	// Merge any unread queued batches so slow clients never block publishers or lose topics.
	select {
	case prev := <-s.ch:
		for _, t := range prev {
			s.dirty[t] = true
		}
	default:
	}
	select {
	case prevBatch := <-s.batchCh:
		for _, t := range prevBatch.Topics {
			s.dirty[t] = true
		}
		for _, sc := range prevBatch.Scopes {
			s.scopes[sc] = struct{}{}
		}
	default:
	}

	topics := make([]Topic, 0, len(s.dirty))
	for t := range s.dirty {
		topics = append(topics, t)
	}
	slices.Sort(topics)
	clear(s.dirty)

	var scopes []ScopedScope
	if len(s.scopes) > 0 {
		scopes = make([]ScopedScope, 0, len(s.scopes))
		for sc := range s.scopes {
			scopes = append(scopes, sc)
		}
		clear(s.scopes)
	}

	select {
	case s.ch <- topics:
	default:
	}
	select {
	case s.batchCh <- InvalidationBatch{Topics: topics, Scopes: scopes}:
	default:
	}
}

func (s *Subscriber) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	close(s.ch)
	close(s.batchCh)
}

// Broker fans out lightweight invalidation topic batches to active SSE subscribers.
type Broker struct {
	mu             sync.RWMutex
	subs           map[*Subscriber]struct{}
	closed         bool
	maxSubscribers int
	coalesceWindow time.Duration
}

// NewBroker creates a ready-to-use in-process SSE topic broker.
func NewBroker(opts ...Option) *Broker {
	b := &Broker{
		subs:           make(map[*Subscriber]struct{}),
		maxSubscribers: defaultMaxSubscribers,
		coalesceWindow: defaultCoalesceWindow,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(b)
		}
	}
	return b
}

// Subscribe registers a subscriber for the specified topics.
func (b *Broker) Subscribe(topics ...Topic) (*Subscriber, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, ErrBrokerClosed
	}
	if len(b.subs) >= b.maxSubscribers {
		return nil, ErrCapacityExceeded
	}

	selected := topics
	if len(selected) == 0 {
		selected = allTopics
	}
	allowed := make(map[Topic]bool, len(selected))
	for _, t := range selected {
		if t != "" {
			allowed[t] = true
		}
	}
	sub := &Subscriber{
		allowed:        allowed,
		coalesceWindow: b.coalesceWindow,
		ch:             make(chan []Topic, 1),
		batchCh:        make(chan InvalidationBatch, 1),
		dirty:          make(map[Topic]bool),
		scopes:         make(map[ScopedScope]struct{}),
	}
	b.subs[sub] = struct{}{}
	return sub, nil
}

// SubscriberCount returns the number of active subscribers.
func (b *Broker) SubscriberCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.subs)
}

// Unsubscribe removes a subscriber and closes its event channel. It is idempotent.
func (b *Broker) Unsubscribe(sub *Subscriber) {
	if sub == nil {
		return
	}
	b.mu.Lock()
	delete(b.subs, sub)
	b.mu.Unlock()
	sub.close()
}

// Publish broadcasts one or more invalidated topics to matching subscribers without blocking.
func (b *Broker) Publish(topics ...Topic) {
	b.PublishScoped(ScopedScope{}, topics...)
}

// PublishScoped broadcasts invalidated topics annotated with workspace/project/domain scope.
func (b *Broker) PublishScoped(scope ScopedScope, topics ...Topic) {
	if len(topics) == 0 {
		return
	}
	b.mu.RLock()
	if b.closed || len(b.subs) == 0 {
		b.mu.RUnlock()
		return
	}
	snapshot := make([]*Subscriber, 0, len(b.subs))
	for sub := range b.subs {
		snapshot = append(snapshot, sub)
	}
	b.mu.RUnlock()

	var scopePtr *ScopedScope
	if scope != (ScopedScope{}) {
		sc := scope
		scopePtr = &sc
	}
	for _, sub := range snapshot {
		sub.enqueue(topics, scopePtr)
	}
}

// Close terminates all active subscribers so SSE handlers exit cleanly on shutdown.
func (b *Broker) Close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	snapshot := make([]*Subscriber, 0, len(b.subs))
	for sub := range b.subs {
		snapshot = append(snapshot, sub)
	}
	clear(b.subs)
	b.mu.Unlock()

	for _, sub := range snapshot {
		sub.close()
	}
}
