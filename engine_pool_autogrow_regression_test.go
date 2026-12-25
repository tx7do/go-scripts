package script_engine

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tx7do/go-scripts/source"
)

// Regression test: AutoGrowEnginePool.Acquire fast path must not return (nil, nil)
// when Close races between checking p.closed and reading from p.pool.
func TestAutoGrowEnginePool_AcquireConcurrentCloseNoNilEngine(t *testing.T) {
	for iter := 0; iter < 50; iter++ {
		p, err := NewAutoGrowEnginePoolWithFactory(2, 4, func(ctx context.Context) (Engine, error) {
			eng := newMockEngine("autogrow-race")
			if err := eng.Init(ctx); err != nil {
				return nil, err
			}
			return eng, nil
		})
		require.NoError(t, err)

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			eng, acqErr := p.Acquire()
			if acqErr == nil {
				assert.NotNil(t, eng, "Acquire returned (nil, nil) on closed pool")
				if eng != nil {
					p.Release(eng)
				}
			}
		}()
		go func() {
			defer wg.Done()
			_ = p.Close()
		}()
		wg.Wait()
	}
}

// Regression test: Manager.GetDefault must not race with Manager.SetDefault.
func TestManager_SetDefaultGetDefaultConcurrent(t *testing.T) {
	m := NewManager()
	e1 := newMockEngine("m1")
	e2 := newMockEngine("m2")
	require.NoError(t, m.Register("a", e1))
	require.NoError(t, m.Register("b", e2))

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			if i%2 == 0 {
				m.SetDefault("a")
			} else {
				m.SetDefault("b")
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			_, _ = m.GetDefault()
		}
	}()
	wg.Wait()
}

// Cover AutoGrowEnginePool and EnginePool wrapper methods end-to-end.
func TestAutoGrowEnginePool_AllWrappers(t *testing.T) {
	ctx := context.Background()
	p, err := NewAutoGrowEnginePoolWithFactory(1, 2, func(ctx context.Context) (Engine, error) {
		eng := newMockEngine("wrap")
		require.NoError(t, eng.Init(ctx))
		return eng, nil
	})
	require.NoError(t, err)
	defer func() { _ = p.Close() }()

	src := source.NewMemSource()
	src.Set("k1", "code1")
	src.Set("k2", "code2")
	p.SetSource(src)
	assert.NotNil(t, p.GetSource())

	assert.NoError(t, p.Load(ctx, "k1"))
	assert.NoError(t, p.LoadMulti(ctx, []string{"k1", "k2"}))
	assert.NoError(t, p.LoadString(ctx, "inline", "code"))

	_, err = p.Execute(ctx)
	assert.NoError(t, err)
	_, err = p.ExecuteFromKey(ctx, "k1")
	assert.NoError(t, err)
	_, err = p.ExecuteFromKeys(ctx, []string{"k1", "k2"})
	assert.NoError(t, err)
	_, err = p.ExecuteString(ctx, "inline", "code")
	assert.NoError(t, err)

	assert.NoError(t, p.RegisterGlobal("g", 123))
	val, err := p.GetGlobal("g")
	assert.NoError(t, err)
	assert.Equal(t, 123, val)

	assert.NoError(t, p.RegisterFunction("fn", func() {}))
	_, err = p.CallFunction(ctx, "fn")
	assert.NoError(t, err)
	assert.NoError(t, p.RegisterModule("mod", map[string]any{}))

	assert.NoError(t, p.StartWatch(ctx, "k1"))
	assert.NoError(t, p.StopWatch("k1"))
	assert.NoError(t, p.GetLastError())
	p.ClearError()

	// Closed pool paths for all wrappers.
	require.NoError(t, p.Close())
	p.SetSource(src)
	assert.Nil(t, p.GetSource())
	assert.Error(t, p.Load(ctx, "k1"))
	assert.Error(t, p.LoadMulti(ctx, []string{"k1"}))
	assert.Error(t, p.LoadString(ctx, "inline", "code"))
	_, err = p.Execute(ctx)
	assert.Error(t, err)
	_, err = p.ExecuteFromKey(ctx, "k1")
	assert.Error(t, err)
	_, err = p.ExecuteFromKeys(ctx, []string{"k1"})
	assert.Error(t, err)
	_, err = p.ExecuteString(ctx, "inline", "code")
	assert.Error(t, err)
	assert.Error(t, p.RegisterGlobal("g", 1))
	_, err = p.GetGlobal("g")
	assert.Error(t, err)
	assert.Error(t, p.RegisterFunction("fn", func() {}))
	_, err = p.CallFunction(ctx, "fn")
	assert.Error(t, err)
	assert.Error(t, p.RegisterModule("mod", map[string]any{}))
	assert.Error(t, p.StartWatch(ctx, "k1"))
	assert.Error(t, p.StopWatch("k1"))
	assert.Error(t, p.GetLastError())
	p.ClearError()
}

func TestEnginePool_AllWrappers(t *testing.T) {
	ctx := context.Background()
	const typ Type = "mock-pool-wrappers"
	require.NoError(t, Register(typ, func() (Engine, error) {
		return newMockEngine(typ), nil
	}))
	defer Unregister(typ)

	p, err := NewEnginePool(1, typ)
	require.NoError(t, err)
	assert.False(t, p.IsClosed())

	src := source.NewMemSource()
	src.Set("k1", "code1")
	src.Set("k2", "code2")
	p.SetSource(src)
	assert.NotNil(t, p.GetSource())

	assert.NoError(t, p.Load(ctx, "k1"))
	assert.NoError(t, p.LoadMulti(ctx, []string{"k1", "k2"}))
	assert.NoError(t, p.LoadString(ctx, "inline", "code"))
	_, err = p.Execute(ctx)
	assert.NoError(t, err)
	_, err = p.ExecuteFromKey(ctx, "k1")
	assert.NoError(t, err)
	_, err = p.ExecuteFromKeys(ctx, []string{"k1", "k2"})
	assert.NoError(t, err)
	_, err = p.ExecuteString(ctx, "inline", "code")
	assert.NoError(t, err)
	assert.NoError(t, p.RegisterGlobal("g", 42))
	v, err := p.GetGlobal("g")
	assert.NoError(t, err)
	assert.Equal(t, 42, v)
	assert.NoError(t, p.RegisterFunction("fn", func() {}))
	_, err = p.CallFunction(ctx, "fn")
	assert.NoError(t, err)
	assert.NoError(t, p.RegisterModule("mod", map[string]any{}))
	assert.NoError(t, p.StartWatch(ctx, "k1"))
	assert.NoError(t, p.StopWatch("k1"))
	assert.NoError(t, p.GetLastError())
	p.ClearError()

	require.NoError(t, p.Close())
	assert.True(t, p.IsClosed())
	assert.NoError(t, p.Close()) // idempotent

	p.SetSource(src)
	assert.Nil(t, p.GetSource())
	assert.Error(t, p.Load(ctx, "k1"))
	assert.Error(t, p.LoadMulti(ctx, []string{"k1"}))
	assert.Error(t, p.LoadString(ctx, "inline", "code"))
	_, err = p.Execute(ctx)
	assert.Error(t, err)
	_, err = p.ExecuteFromKey(ctx, "k1")
	assert.Error(t, err)
	_, err = p.ExecuteFromKeys(ctx, []string{"k1"})
	assert.Error(t, err)
	_, err = p.ExecuteString(ctx, "inline", "code")
	assert.Error(t, err)
	assert.Error(t, p.RegisterGlobal("g", 1))
	_, err = p.GetGlobal("g")
	assert.Error(t, err)
	assert.Error(t, p.RegisterFunction("fn", func() {}))
	_, err = p.CallFunction(ctx, "fn")
	assert.Error(t, err)
	assert.Error(t, p.RegisterModule("mod", map[string]any{}))
	assert.Error(t, p.StartWatch(ctx, "k1"))
	assert.Error(t, p.StopWatch("k1"))
	assert.Error(t, p.GetLastError())
	p.ClearError()
}
