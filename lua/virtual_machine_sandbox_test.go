package lua

import (
	"testing"

	"github.com/stretchr/testify/assert"
	Lua "github.com/yuin/gopher-lua"
)

// Regression test: a sandboxed VM reusing a pooled LState from an unrestricted
// VM must not inherit package / require / dofile / loadfile / load / loadstring.
func TestVirtualMachine_SandboxStripsRecycledPackageAndBaseLoaders(t *testing.T) {
	// First VM opens all standard libraries and returns its LState to the pool.
	unrestricted := newVirtualMachine(nil)
	assert.NotEqual(t, Lua.LNil, unrestricted.L.GetGlobal("require"))
	assert.NotEqual(t, Lua.LNil, unrestricted.L.GetGlobal("package"))
	unrestricted.Destroy()

	// Second VM allows only math; recycled LState must have dangerous loaders stripped.
	sandbox := newVirtualMachine([]string{AllowedLibMath})
	defer sandbox.Destroy()

	for _, name := range []string{"package", "require", "dofile", "loadfile", "load", "loadstring"} {
		assert.Equal(t, Lua.LNil, sandbox.L.GetGlobal(name), "expected %q to be stripped in sandbox", name)
	}
}
