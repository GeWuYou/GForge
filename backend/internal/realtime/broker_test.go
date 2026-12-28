// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package realtime

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestBrokerCoalescingAndFiltering(t *testing.T) {
	b := NewBroker(WithCoalesceWindow(40 * time.Millisecond))
	defer b.Close()

	subAll, err := b.Subscribe()
	if err != nil {
		t.Fatalf("Subscribe(all) failed: %v", err)
	}
	subPalette, err := b.Subscribe(TopicPalette)
	if err != nil {
		t.Fatalf("Subscribe(palette) failed: %v", err)
	}

	b.Publish(TopicWorkspace)
	b.Publish(TopicPalette, TopicWorkspace)
	b.Publish(TopicDelivery)

	select {
	case batch := <-subAll.Events():
		want := []Topic{TopicDelivery, TopicPalette, TopicWorkspace}
		if !slices.Equal(batch, want) {
			t.Fatalf("subAll got %v, want %v", batch, want)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for coalesced subAll batch")
	}

	select {
	case batch := <-subPalette.Events():
		want := []Topic{TopicPalette}
		if !slices.Equal(batch, want) {
			t.Fatalf("subPalette got %v, want %v", batch, want)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for filtered subPalette batch")
	}
}

func TestBrokerSlowConsumerMergesWithoutLosingTopics(t *testing.T) {
	b := NewBroker(WithCoalesceWindow(0))
	defer b.Close()

	sub, err := b.Subscribe(TopicWorkspace, TopicPalette, TopicDoctor)
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}

	// Publish three separate flushes without reading in between.
	b.Publish(TopicWorkspace)
	b.Publish(TopicPalette)
	b.Publish(TopicDoctor)

	select {
	case batch := <-sub.Events():
		want := []Topic{TopicDoctor, TopicPalette, TopicWorkspace}
		if !slices.Equal(batch, want) {
			t.Fatalf("merged batch = %v, want %v", batch, want)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for merged batch")
	}
}

func TestBrokerCloseUnblocksAndRejectsNewSubscribers(t *testing.T) {
	b := NewBroker(WithCoalesceWindow(10 * time.Millisecond))
	sub, err := b.Subscribe()
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for range sub.Events() {
		}
	}()

	b.Close()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("subscriber channel did not close on Broker.Close")
	}

	if _, err := b.Subscribe(); !errors.Is(err, ErrBrokerClosed) {
		t.Fatalf("Subscribe after Close err = %v, want ErrBrokerClosed", err)
	}
}

func TestBrokerConcurrentRaceSafety(_ *testing.T) {
	b := NewBroker(WithCoalesceWindow(5 * time.Millisecond))
	defer b.Close()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sub, err := b.Subscribe(AllTopics()...)
			if err != nil {
				return
			}
			defer b.Unsubscribe(sub)
			for j := 0; j < 20; j++ {
				b.Publish(TopicPalette, TopicWorkspace)
				select {
				case <-sub.Events():
				default:
				}
			}
		}()
	}
	wg.Wait()
}

func TestBrokerBatchesNoSnowballFromUnreadLegacyChannel(t *testing.T) {
	b := NewBroker(WithCoalesceWindow(0))
	defer b.Close()

	sub, err := b.Subscribe(TopicUpdate, TopicPalette)
	if err != nil {
		t.Fatalf("Subscribe failed: %v", err)
	}

	b.Publish(TopicUpdate)
	select {
	case first := <-sub.Batches():
		if !slices.Equal(first.Topics, []Topic{TopicUpdate}) {
			t.Fatalf("first batch = %v, want [%s]", first.Topics, TopicUpdate)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for first batch")
	}

	// Never read sub.Events(); subsequent publish on a different topic must not re-deliver TopicUpdate.
	b.Publish(TopicPalette)
	select {
	case second := <-sub.Batches():
		want := []Topic{TopicPalette}
		if !slices.Equal(second.Topics, want) {
			t.Fatalf("second batch = %v, want %v (topic snowballed from legacy channel)", second.Topics, want)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for second batch")
	}
}
