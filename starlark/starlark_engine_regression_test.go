package starlark

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStarlarkEngine_RegisterFunctionNilDoesNotPanic(t *testing.T) {
	eng, err := newStarlarkEngine()
	require.NoError(t, err)
	require.NoError(t, eng.Init(context.Background()))
	defer func() { _ = eng.Close() }()
	assert.Error(t, eng.RegisterFunction("bad", nil))
}

// Regression test: GetGlobal / CallFunction concurrently with Close must not deadlock.
func TestStarlarkEngine_ConcurrentCloseNoDeadlock(t *testing.T) {
	for i := 0; i < 20; i++ {
		eng, err := newStarlarkEngine()
		require.NoError(t, err)
		require.NoError(t, eng.Init(context.Background()))
		require.NoError(t, eng.RegisterGlobal("x", 10))
		require.NoError(t, eng.RegisterFunction("add", func(a, b int) int { return a + b }))

		var wg sync.WaitGroup
		wg.Add(3)
		go func() {
			defer wg.Done()
			_, _ = eng.GetGlobal("x")
		}()
		go func() {
			defer wg.Done()
			_, _ = eng.CallFunction(context.Background(), "add", 1, 2)
		}()
		go func() {
			defer wg.Done()
			_ = eng.Close()
		}()
		wg.Wait()
	}
}
