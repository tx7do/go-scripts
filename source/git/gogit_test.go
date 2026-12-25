package git

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
