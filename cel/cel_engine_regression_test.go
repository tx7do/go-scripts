package cel

import (
	"context"
	"testing"

	"github.com/google/cel-go/common/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCELEngine_RegisterFunctionNilDoesNotPanic(t *testing.T) {
	eng, err := newCELEngine()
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
	require.NoError(t, eng.LoadString(context.Background(), "rule.cel", "1 + 1"))
	require.NoError(t, eng.LoadString(context.Background(), "rule.cel", "2 + 3"))
	assert.Len(t, eng.programs, 1)
	out, err := eng.Execute(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(5), out)
}

func TestCELUtils_NullArgAndNonStringMapKey(t *testing.T) {
	// celValToGo must handle non-string map keys without panicking.
	m := types.NewDynamicMap(types.DefaultTypeAdapter, map[int64]string{1: "one"})
	got := celValToGo(m)
	assert.Equal(t, map[string]any{"1": "one"}, got)

	// createBinding must handle CEL null argument without panicking.
	require.NotPanics(t, func() {
		eng, err := newCELEngine()
		require.NoError(t, err)
		require.NoError(t, eng.Init(context.Background()))
		defer func() { _ = eng.Close() }()
		require.NoError(t, eng.RegisterFunction("acceptStr", func(s string) string { return "ok:" + s }))
		fi := eng.hostFuncs["acceptStr"]
		binding := createBinding(fi)
		res := binding(types.NullValue)
		assert.Equal(t, types.String("ok:"), res)
	})
}
