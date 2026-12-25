package source

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type blockingSource struct {
	block chan struct{}
}

func (b *blockingSource) Load(_ context.Context, _ string) (string, error) {
	<-b.block
	return "", errors.New("unblocked")
}

func (b *blockingSource) Close() error { return nil }

// Regression test: MultiSource(FirstOK) must return when ctx is canceled even
// if a sub-source ignores ctx cancellation.
func TestMultiSource_FirstOKRespectsContextCancel(t *testing.T) {
	blocker := &blockingSource{block: make(chan struct{})}
	defer close(blocker.block)

	ms, err := NewMultiSource(MultiStrategyFirstOK, blocker)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err = ms.Load(ctx, "k")
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 500*time.Millisecond)
}

type mockWatchSource struct {
	ch chan struct{}
}

func (m *mockWatchSource) Load(_ context.Context, _ string) (string, error) { return "", nil }
func (m *mockWatchSource) Close() error                                     { return nil }
func (m *mockWatchSource) Watch(_ context.Context, _ string) (<-chan struct{}, error) {
	return m.ch, nil
}

func TestMultiSource_WatchFansInAllSubSources(t *testing.T) {
	w1 := &mockWatchSource{ch: make(chan struct{}, 1)}
	w2 := &mockWatchSource{ch: make(chan struct{}, 1)}
	ms, err := NewMultiSource(MultiStrategyFallback, w1, w2)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	merged, err := ms.Watch(ctx, "k")
	require.NoError(t, err)

	w2.ch <- struct{}{}
	select {
	case <-merged:
	case <-time.After(time.Second):
		t.Fatal("expected signal from second watcher")
	}

	w1.ch <- struct{}{}
	select {
	case <-merged:
	case <-time.After(time.Second):
		t.Fatal("expected signal from first watcher")
	}
	close(w1.ch)
	close(w2.ch)
}
