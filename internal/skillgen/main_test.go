package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCommittedSkillIsCurrent fails when skills/flashduty-tools differs from
// what the generator renders from the current tool registry; run
// go generate ./skills to update it.
func TestCommittedSkillIsCurrent(t *testing.T) {
	want, err := render()
	require.NoError(t, err)

	got := map[string]string{}
	dir := os.DirFS(filepath.Join("../../skills", dir))
	require.NoError(t, fs.WalkDir(dir, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := fs.ReadFile(dir, p)
		got[p] = string(content)
		return err
	}))
	require.Equal(t, want, got, "skills/flashduty-tools is stale: run go generate ./skills")
}
