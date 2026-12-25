package yaegi

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestYaegiEngine_RegisterFunctionNilAndInitRollback(t *testing.T) {
	eng, err := newYaegiEngine()
	require.NoError(t, err)

	boom := errors.New("hook boom")
	require.NoError(t, eng.AddRuntimeHook(func(ctx context.Context) error {
		return boom
	}))
	err = eng.Init(context.Background())
	require.ErrorIs(t, err, boom)
	assert.False(t, eng.IsInitialized())
	assert.Nil(t, eng.interp)

	eng2, err := newYaegiEngine()
	require.NoError(t, err)
	require.NoError(t, eng2.Init(context.Background()))
	defer func() { _ = eng2.Close() }()

	err = eng2.RegisterFunction("bad", nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "expects a func type")

	require.NoError(t, eng2.LoadString(context.Background(), "echo.go", `func echo(s string) string { return "hi:" + s }`))
	_, err = eng2.Execute(context.Background())
	require.NoError(t, err)
	_, err = eng2.CallFunction(context.Background(), "echo")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "expects 1 args, got 0")
	res, err := eng2.CallFunction(context.Background(), "echo", nil)
	require.NoError(t, err)
	assert.Equal(t, "hi:", res)
}
