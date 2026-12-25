package http

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReader_CloseStopsWatcher(t *testing.T) {
	r := &Reader{
		client:    &http.Client{},
		baseURL:   "http://example.com/",
		checksums: map[string]uint32{"k": 1},
	}

	ch, err := r.Watch(context.Background(), "k")
	require.NoError(t, err)

	require.NoError(t, r.Close())

	select {
	case _, ok := <-ch:
		assert.False(t, ok, "expected watch channel to close immediately on Reader.Close")
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for watch channel to close on Reader.Close")
	}
}
