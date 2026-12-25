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
