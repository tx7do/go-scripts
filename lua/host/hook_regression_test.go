package host

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	lua "github.com/yuin/gopher-lua"
)

type noopHookEngine struct{}

func (noopHookEngine) RegisterHook(string, string) error              { return nil }
func (noopHookEngine) RegisterCallback(string, *lua.LState, *lua.LFunction) {}
func (noopHookEngine) AddScript(string, interface{}) error              { return nil }
func (noopHookEngine) ListHooks() []string                              { return nil }

func TestHookAPI_AddScriptRejectsNilNameOrSourceWithNilLogger(t *testing.T) {
	L := lua.NewState()
	defer L.Close()

	RegisterHookAPI(L, noopHookEngine{}, nil)

	require.NoError(t, L.DoString(`
		local h = require("kratos_hook")
		ok, err = h.add_script("on_login", {})
	`))
	assert.Equal(t, lua.LFalse, L.GetGlobal("ok"))
	assert.Contains(t, L.GetGlobal("err").String(), "non-nil")
}
