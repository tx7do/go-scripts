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
