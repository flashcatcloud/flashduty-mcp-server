package main

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCommittedSkillIsCurrent fails when the generated files of the
// flashduty-mcp skill (reference/toolsets.md and every file under
// reference/toolsets/) differ from what the generator renders from the
// current tool registry; run go generate ./skills to update them.
func TestCommittedSkillIsCurrent(t *testing.T) {
	want, err := render()
	require.NoError(t, err)

	ref := os.DirFS(filepath.Join("../../skills", dir))
	content, err := fs.ReadFile(ref, index)
	require.NoError(t, err)
	got := map[string]string{index: string(content)}
	require.NoError(t, fs.WalkDir(ref, "toolsets", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := fs.ReadFile(ref, p)
		got[path.Clean(p)] = string(content)
		return err
	}))
	require.Equal(t, want, got, "skills/%s is stale: run go generate ./skills", dir)
}
