package convert

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	lua "github.com/yuin/gopher-lua"
)

func TestToLuaValue_AndToGoValue_PrimitivesAndCollections(t *testing.T) {
	L := lua.NewState()
	defer L.Close()

	// Primitives Go -> Lua -> Go
	assert.Equal(t, lua.LNil, ToLuaValue(L, nil))
	assert.Equal(t, lua.LString("raw"), ToLuaValue(L, lua.LString("raw")))
	assert.Equal(t, true, ToGoValue(ToLuaValue(L, true)))
	assert.Equal(t, "hello", ToGoValue(ToLuaValue(L, "hello")))
	assert.Equal(t, float64(1), ToGoValue(ToLuaValue(L, int(1))))
	assert.Equal(t, float64(2), ToGoValue(ToLuaValue(L, int8(2))))
	assert.Equal(t, float64(3), ToGoValue(ToLuaValue(L, int16(3))))
	assert.Equal(t, float64(4), ToGoValue(ToLuaValue(L, int32(4))))
	assert.Equal(t, float64(5), ToGoValue(ToLuaValue(L, int64(5))))
	assert.Equal(t, float64(6), ToGoValue(ToLuaValue(L, uint(6))))
	assert.Equal(t, float64(7), ToGoValue(ToLuaValue(L, uint8(7))))
	assert.Equal(t, float64(8), ToGoValue(ToLuaValue(L, uint16(8))))
	assert.Equal(t, float64(9), ToGoValue(ToLuaValue(L, uint32(9))))
	assert.Equal(t, float64(10), ToGoValue(ToLuaValue(L, uint64(10))))
	assert.Equal(t, float64(1.5), ToGoValue(ToLuaValue(L, float32(1.5))))
	assert.Equal(t, float64(2.5), ToGoValue(ToLuaValue(L, float64(2.5))))

	assert.Nil(t, ToGoValue(nil))
	assert.Nil(t, ToGoValue(lua.LNil))
	assert.Nil(t, ToGoValue(L.NewFunction(func(L *lua.LState) int { return 0 })))

	// Map Go -> Lua -> Go
	inMap := map[string]any{
		"name":   "alice",
		"score":  float64(99),
		"active": true,
		"nested": map[string]any{"k": "v"},
	}
	gotMap, ok := ToGoValue(ToLuaValue(L, inMap)).(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "alice", gotMap["name"])
	assert.Equal(t, float64(99), gotMap["score"])
	assert.Equal(t, true, gotMap["active"])

	// Slice Go -> Lua -> Go
	inSlice := []any{"a", float64(2), true}
	gotSlice, ok := ToGoValue(ToLuaValue(L, inSlice)).([]any)
	require.True(t, ok)
	assert.Equal(t, inSlice, gotSlice)

	// Typed Go slice and map via reflection
	typedSlice := []string{"x", "y"}
	gotTypedSlice, ok := ToGoValue(ToLuaValue(L, typedSlice)).([]any)
	require.True(t, ok)
	assert.Equal(t, []any{"x", "y"}, gotTypedSlice)

	typedMap := map[string]int{"a": 1, "b": 2}
	gotTypedMap, ok := ToGoValue(ToLuaValue(L, typedMap)).(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(1), gotTypedMap["a"])
	assert.Equal(t, float64(2), gotTypedMap["b"])

	// Nil pointer via reflection
	var p *int
	assert.Equal(t, lua.LNil, ToLuaValue(L, p))
}

func TestToString_ToNumber_ToBool(t *testing.T) {
	assert.Equal(t, "hi", ToString(lua.LString("hi")))
	assert.Equal(t, "42", ToString(lua.LNumber(42)))
	assert.Equal(t, "", ToString(lua.LNil))

	assert.Equal(t, float64(3.14), ToNumber(lua.LNumber(3.14)))
	assert.Equal(t, float64(0), ToNumber(lua.LString("nope")))

	assert.True(t, ToBool(lua.LTrue))
	assert.False(t, ToBool(lua.LFalse))
	assert.False(t, ToBool(lua.LNil))
}
