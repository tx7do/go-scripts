package expr

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExprEngine_RegisterFunctionNilDoesNotPanic(t *testing.T) {
	eng, err := newExprEngine()
	require.NoError(t, err)
	require.NoError(t, eng.Init(context.Background()))
	defer func() { _ = eng.Close() }()

	err = eng.RegisterFunction("bad", nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "expects a func type")

	require.NoError(t, eng.RegisterFunction("echo", func(s string) string { return "hi:" + s }))
	_, err = eng.CallFunction(context.Background(), "echo")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "expects 1 args, got 0")
	res, err := eng.CallFunction(context.Background(), "echo", nil)
	require.NoError(t, err)
	assert.Equal(t, "hi:", res)

	// Hot reload: same name replaces in place instead of appending duplicates.
	require.NoError(t, eng.LoadString(context.Background(), "rule.expr", "1 + 1"))
	require.NoError(t, eng.LoadString(context.Background(), "rule.expr", "2 + 3"))
	assert.Len(t, eng.programs, 1)
	out, err := eng.Execute(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 5, out)
}
