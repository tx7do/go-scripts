package git

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGoGit_BuildClientOptionsAndHelpers(t *testing.T) {
	// No auth.
	opts, err := newGoGit(&configOptions{}).buildClientOptions()
	require.NoError(t, err)
	assert.Nil(t, opts)

	// Token auth.
	opts, err = newGoGit(&configOptions{auth: authConfig{token: "tok"}}).buildClientOptions()
	require.NoError(t, err)
	assert.Len(t, opts, 1)

	// Basic auth.
	opts, err = newGoGit(&configOptions{auth: authConfig{username: "u", password: "p"}}).buildClientOptions()
	require.NoError(t, err)
	assert.Len(t, opts, 1)

	// Missing SSH key must return an explicit error (not silent nil).
	opts, err = newGoGit(&configOptions{auth: authConfig{sshKey: "/nonexistent/key"}}).buildClientOptions()
	assert.Error(t, err)
	assert.Nil(t, opts)
	assert.Contains(t, err.Error(), "load ssh key")

	// isFullRef.
	assert.True(t, isFullRef("refs/heads/main"))
	assert.True(t, isFullRef("refs/tags/v1.0"))
	assert.False(t, isFullRef("main"))
	assert.False(t, isFullRef("HEAD"))
	assert.False(t, isFullRef("refs/"))

	// Error paths on non-repo directory.
	empty := t.TempDir()
	g := newGoGit(&configOptions{})
	_, err = g.HeadHash(empty)
	assert.Error(t, err)
	assert.Error(t, g.Pull(context.Background(), empty))
	gBad := newGoGit(&configOptions{auth: authConfig{sshKey: "/nonexistent/key"}})
	assert.Error(t, gBad.Clone(context.Background(), "https://example.com/repo.git", empty, "main", 1))
}

func TestReader_CloseStopsWatcher(t *testing.T) {
	r := &Reader{
		path:         t.TempDir(),
		pullInterval: time.Hour,
		hashes:       map[string]string{"k": "abc"},
	}
	ch, err := r.Watch(context.Background(), "k")
	require.NoError(t, err)
	require.NoError(t, r.Close())
	select {
	case _, ok := <-ch:
		assert.False(t, ok, "expected watch channel closed on Reader.Close")
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for watch channel close")
	}
}

// Regression test: goGit.ReadFile must reject keys that escape localPath.
func TestGoGit_ReadFilePreventsPathTraversal(t *testing.T) {
	parent := t.TempDir()
	repoDir := filepath.Join(parent, "repo")
	require.NoError(t, os.MkdirAll(repoDir, 0o755))

	secretFile := filepath.Join(parent, "secret.txt")
	require.NoError(t, os.WriteFile(secretFile, []byte("top-secret"), 0o600))

	scriptFile := filepath.Join(repoDir, "ok.lua")
	require.NoError(t, os.WriteFile(scriptFile, []byte("return 1"), 0o600))

	g := newGoGit(&configOptions{})

	// Valid key inside repo works.
	data, err := g.ReadFile(repoDir, "ok.lua")
	require.NoError(t, err)
	assert.Equal(t, "return 1", string(data))

	// Traversal attempts are rejected.
	for _, key := range []string{"../secret.txt", "sub/../../secret.txt", ".."} {
		_, err := g.ReadFile(repoDir, key)
		assert.Error(t, err, "expected error for traversal key %q", key)
		assert.Contains(t, err.Error(), "escapes repository root")
	}

	// Cleanup removes repoDir.
	require.NoError(t, g.Cleanup(repoDir))
	_, err = os.Stat(repoDir)
	assert.True(t, os.IsNotExist(err))
}
