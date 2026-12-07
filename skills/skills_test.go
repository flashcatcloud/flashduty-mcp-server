package skills_test

import (
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/flashcatcloud/flashduty-mcp-server/pkg/flashduty"
	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

var (
	// codeSpan is a Markdown inline code span.
	codeSpan = regexp.MustCompile("`([^`]+)`")
	// toolCall is a code span written as a call: `query_incidents(since="24h")`.
	toolCall = regexp.MustCompile(`^([a-z][a-z0-9_-]*_[a-z0-9_-]+)\(`)
	// hyphenName is a bare lowercase name with a hyphen, the shape of a
	// generated tool (incident_post-mortem-info), a toolset (oncall-schedules)
	// or a skill (flashduty-on-call). Argument and field names never have one.
	hyphenName = regexp.MustCompile(`^[a-z][a-z0-9_]*(-[a-z0-9_]+)+$`)
)

// TestSkillsNameExistingToolsAndToolsets checks every tool, toolset and skill
// name the skills mention against the server's registry, so a skill never
// sends an agent after a tool that no toolset provides.
func TestSkillsNameExistingToolsAndToolsets(t *testing.T) {
	group, err := flashduty.DefaultToolsetGroup(nil, false, translations.NullTranslationHelper)
	require.NoError(t, err)
	tools := group.ToolMetadataMap()
	names := map[string]bool{"full": true}
	for name := range tools {
		names[name] = true
	}
	for name := range group.Toolsets {
		names[name] = true
	}
	for name := range group.Aliases {
		names[name] = true
	}

	dir := os.DirFS(".")
	skillFiles, err := fs.Glob(dir, "*/SKILL.md")
	require.NoError(t, err)
	require.NotEmpty(t, skillFiles)
	for _, p := range skillFiles {
		names[path.Dir(p)] = true
	}

	mentioned := 0
	require.NoError(t, fs.WalkDir(dir, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return err
		}
		content, err := fs.ReadFile(dir, p)
		if err != nil {
			return err
		}
		for _, m := range codeSpan.FindAllStringSubmatch(string(content), -1) {
			span := m[1]
			if call := toolCall.FindStringSubmatch(span); call != nil {
				mentioned++
				_, ok := tools[call[1]]
				require.True(t, ok, "%s calls unknown tool %q", p, call[1])
			} else if hyphenName.MatchString(span) {
				mentioned++
				require.True(t, names[span], "%s names unknown tool, toolset or skill %q", p, span)
			}
		}
		return nil
	}))
	require.Positive(t, mentioned)
}
