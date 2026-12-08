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
	// or a skill (flashduty-mcp). Argument and field names never have one.
	hyphenName = regexp.MustCompile(`^[a-z][a-z0-9_]*(-[a-z0-9_]+)+$`)
	// skillPath is a code span naming a file of the skill by its path from
	// the skill directory: `reference/incident.md`.
	skillPath = regexp.MustCompile(`^(SKILL\.md|reference/[a-z0-9/_-]+\.md)$`)
	// mdLink is a Markdown link to a file, relative to the linking file.
	mdLink = regexp.MustCompile(`\]\(([^)#]+\.md)\)`)
)

// TestSkillsNameExistingToolsAndToolsets checks every tool, toolset and skill
// name the skills mention against the server's registry, so a skill never
// sends an agent after a tool that no toolset provides, and checks that every
// file a skill points to (a path code span or a Markdown link) exists. Every
// file of a skill is Markdown, so the check covers all of it.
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

	exists := func(p string) bool {
		_, err := fs.Stat(dir, p)
		return err == nil
	}
	mentioned, pointed := 0, 0
	for _, skillMD := range skillFiles {
		skill := path.Dir(skillMD)
		require.NoError(t, fs.WalkDir(dir, skill, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			require.True(t, strings.HasSuffix(p, ".md"), "%s is not Markdown", p)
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
				} else if skillPath.MatchString(span) {
					pointed++
					require.True(t, exists(path.Join(skill, span)), "%s points to missing file %q", p, span)
				}
			}
			for _, m := range mdLink.FindAllStringSubmatch(string(content), -1) {
				pointed++
				require.True(t, exists(path.Join(path.Dir(p), m[1])), "%s links to missing file %q", p, m[1])
			}
			return nil
		}))
	}
	require.Positive(t, mentioned)
	require.Positive(t, pointed)
}
