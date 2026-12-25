package gpython

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGPythonEngine_RegisterFunctionNilAndInitRollback(t *testing.T) {
	eng, err := newGPythonEngine()
	require.NoError(t, err)
	boom := errors.New("hook boom")
	require.NoError(t, eng.AddRuntimeHook(func(ctx context.Context) error { return boom }))
	err = eng.Init(context.Background())
	require.ErrorIs(t, err, boom)
	assert.False(t, eng.IsInitialized())

	eng2, err := newGPythonEngine()
	require.NoError(t, err)
	require.NoError(t, eng2.Init(context.Background()))
	defer func() { _ = eng2.Close() }()
	assert.Error(t, eng2.RegisterFunction("bad", nil))
}

// Regression test: CallFunction concurrently with Close must not deadlock.
func TestGPythonEngine_CallFunctionConcurrentClose(t *testing.T) {
	for i := 0; i < 20; i++ {
		eng, err := newGPythonEngine()
		require.NoError(t, err)
		require.NoError(t, eng.Init(context.Background()))
		require.NoError(t, eng.RegisterFunction("add", func(a, b int) int { return a + b }))

		var wg sync.WaitGroup
		wg.Add(2)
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
