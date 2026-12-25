package host

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	lua "github.com/yuin/gopher-lua"
)

func TestUtilAPI_FunctionsAndSleepEdgeCases(t *testing.T) {
	L := lua.NewState()
	defer L.Close()

	RegisterUtilAPI(L, nil)
	L.PreloadModule("fast_util", LoaderUtil(nil, 10*time.Millisecond))

	script := `
		local u = require("fast_util")
		local ts = u.time()
		local ms = u.timestamp()
		local d = u.date()
		local d2 = u.date("2006-01-02")
		assert(ts > 0)
		assert(ms > 0)
		assert(#d > 0)
		assert(#d2 == 10)
		u.sleep(-1)
		u.sleep(0)
		return true
	`
	require.NoError(t, L.DoString(script))
	assert.Equal(t, lua.LTrue, L.Get(-1))

	// Regression: +Inf and NaN must not overflow sleep duration.
	L.SetGlobal("inf", lua.LNumber(math.Inf(1)))
	L.SetGlobal("nan", lua.LNumber(math.NaN()))
	start := time.Now()
	require.NoError(t, L.DoString(`local u = require("fast_util"); u.sleep(nan); u.sleep(inf)`))
	elapsed := time.Since(start)
	assert.GreaterOrEqual(t, elapsed, 5*time.Millisecond)
	assert.Less(t, elapsed, 200*time.Millisecond)
}
