package source

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type gatedRemoteSource struct {
	mu      sync.Mutex
	calls   int
	entered chan struct{}
	release chan struct{}
	values  []string
}

func (g *gatedRemoteSource) Load(_ context.Context, _ string) (string, error) {
	g.mu.Lock()
	idx := g.calls
	g.calls++
	val := g.values[idx]
	g.mu.Unlock()

	if idx == 0 {
		close(g.entered)
		<-g.release
	}
	return val, nil
}

func (g *gatedRemoteSource) Close() error { return nil }

// Regression test: Invalidate(key) firing while remote.Load is in flight must
// prevent the stale value from being written into the cache.
func TestCachedSource_InvalidateWinsOverInflightLoad(t *testing.T) {
	remote := &gatedRemoteSource{
		entered: make(chan struct{}),
		release: make(chan struct{}),
		values:  []string{"stale", "fresh"},
	}
	cs, err := NewCachedSource(remote)
	require.NoError(t, err)
	defer func() { _ = cs.Close() }()

	done := make(chan string, 1)
	go func() {
		v, loadErr := cs.Load(context.Background(), "k")
		require.NoError(t, loadErr)
		done <- v
	}()

	<-remote.entered
	cs.Invalidate("k")
	close(remote.release)

	assert.Equal(t, "stale", <-done)

	// Next Load must NOT hit the cache with "stale"; it must re-fetch "fresh".
	next, err := cs.Load(context.Background(), "k")
	require.NoError(t, err)
	assert.Equal(t, "fresh", next)
	assert.Eventually(t, func() bool {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		return remote.calls == 2
	}, time.Second, 10*time.Millisecond)
}
