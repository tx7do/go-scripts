package lua

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	scriptEngine "github.com/tx7do/go-scripts"
	"github.com/tx7do/go-scripts/source"
)

type failingWatchSource struct {
	source.Reader
	watchErr error
}

func (f *failingWatchSource) Watch(_ context.Context, _ string) (<-chan struct{}, error) {
	return nil, f.watchErr
}

// Regression test: ExecuteSync must honor caller ctx cancellation even when Quota is unset.
func TestLuaEngine_ExecuteSyncHonorsCtxWithoutQuota(t *testing.T) {
	eng, err := newLuaEngine()
	require.NoError(t, err)
	require.NoError(t, eng.Init(context.Background()))
	defer func() { _ = eng.Close() }()

	require.NoError(t, eng.LoadString(context.Background(), "spin", "while true do end"))

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err = eng.ExecuteSync(ctx)
	require.Error(t, err)
	assert.True(t, errors.Is(err, scriptEngine.ErrQuotaExceeded), "expected ErrQuotaExceeded, got %v", err)
}

// Regression test: Init must roll back state (destroy VM, IsInitialized == false) if a RuntimeHook fails.
func TestLuaEngine_InitRollbackOnHookError(t *testing.T) {
	eng, err := newLuaEngine()
	require.NoError(t, err)
	hookErr := errors.New("boom")
	require.NoError(t, eng.AddRuntimeHook(func(ctx context.Context) error {
		return hookErr
	}))

	err = eng.Init(context.Background())
	require.ErrorIs(t, err, hookErr)
	assert.False(t, eng.IsInitialized())
	assert.Nil(t, eng.vm)
}

// Regression test: StartWatch must delete the watcher entry if watcher.Watch returns an error.
func TestLuaEngine_StartWatchCleansUpOnWatchError(t *testing.T) {
	eng, err := newLuaEngine()
	require.NoError(t, err)
	require.NoError(t, eng.Init(context.Background()))
	defer func() { _ = eng.Close() }()

	mem := source.NewMemSource()
	mem.Set("k", "return 1")
	eng.SetSource(&failingWatchSource{
		Reader:   mem,
		watchErr: errors.New("watch failed"),
	})

	require.NoError(t, eng.StartWatch(context.Background(), "k"))
	assert.Eventually(t, func() bool {
		eng.watchersMu.Lock()
		defer eng.watchersMu.Unlock()
		_, exists := eng.watchers["k"]
		return !exists
	}, time.Second, 10*time.Millisecond)
}

// Regression test: virtualMachine.Destroy must be idempotent.
func TestVirtualMachine_DestroyIdempotent(t *testing.T) {
	vm := newVirtualMachine(nil)
	vm.Destroy()
	assert.Nil(t, vm.L)
	vm.Destroy() // must not double-return nil or panic
}
