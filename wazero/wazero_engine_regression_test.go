package wazero

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// Regression test: LoadString concurrently with Close must not deadlock.
func TestWazeroEngine_LoadStringConcurrentClose(t *testing.T) {
	// Minimal valid WASM binary header (magic + version).
	minimalWasm := string([]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00})
	for i := 0; i < 20; i++ {
		eng, err := newWazeroEngine()
		require.NoError(t, err)
		require.NoError(t, eng.Init(context.Background()))

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = eng.LoadString(context.Background(), "m", minimalWasm)
		}()
		go func() {
			defer wg.Done()
			_ = eng.Close()
		}()
		wg.Wait()
	}
}
