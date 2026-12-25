package js

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJavaScriptEngine_InitRollbackOnHookError(t *testing.T) {
	eng, err := newJavascriptEngine()
	require.NoError(t, err)
	boom := errors.New("hook boom")
	require.NoError(t, eng.AddRuntimeHook(func(ctx context.Context) error { return boom }))
	err = eng.Init(context.Background())
	require.ErrorIs(t, err, boom)
	assert.False(t, eng.IsInitialized())
	assert.Nil(t, eng.runtime)
}

// Regression test: GetGlobal / CallFunction must treat goja.Undefined() as not found.
func TestJavaScriptEngine_UndefinedGlobalAndFunction(t *testing.T) {
	eng, err := newJavascriptEngine()
	require.NoError(t, err)
	require.NoError(t, eng.Init(context.Background()))
	defer func() { _ = eng.Close() }()

	_, err = eng.GetGlobal("does_not_exist")
	assert.Error(t, err)

	_, err = eng.CallFunction(context.Background(), "does_not_exist")
	assert.Error(t, err)
}

// Regression test: panics inside ExecuteString / CallFunction must be returned
// as errors, not silently swallowed as (nil, nil).
func TestJavaScriptEngine_PanicRecoveryReturnsError(t *testing.T) {
	eng, err := newJavascriptEngine()
	require.NoError(t, err)
	require.NoError(t, eng.Init(context.Background()))
	defer func() { _ = eng.Close() }()

	require.NoError(t, eng.RegisterFunction("boom", func() {
		panic("kaboom")
	}))

	_, err = eng.ExecuteString(context.Background(), "panic_exec", "boom()")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "kaboom")

	_, err = eng.CallFunction(context.Background(), "boom")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "kaboom")
}
