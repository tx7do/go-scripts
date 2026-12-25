package tcl

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTCLEngine_RegisterFunctionNilDoesNotPanic(t *testing.T) {
	eng, err := newTCLEngine()
	require.NoError(t, err)
	require.NoError(t, eng.Init(context.Background()))
	defer func() { _ = eng.Close() }()
	assert.Error(t, eng.RegisterFunction("bad", nil))
}

// Regression test: CallFunction concurrently with Close must not deadlock.
func TestTCLEngine_CallFunctionConcurrentClose(t *testing.T) {
	eng, err := newTCLEngine()
	require.NoError(t, err)
	require.NoError(t, eng.Init(context.Background()))
	require.NoError(t, eng.RegisterFunction("add", func(a, b int) int { return a + b }))

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			_, _ = eng.CallFunction(context.Background(), "add", 1, 2)
		}
	}()
	go func() {
		defer wg.Done()
		_ = eng.Close()
	}()
	wg.Wait()
}
