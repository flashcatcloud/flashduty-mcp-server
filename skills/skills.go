// Package skills holds the Flashduty agent skills, one directory per skill
// with a SKILL.md and optional references. The directory is used as-is by
// skills installers and served over MCP by Register.
package skills

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"strings"

	mcpskills "github.com/modelcontextprotocol/go-sdk/extensions/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.yaml.in/yaml/v3"
)

//go:generate go run ../internal/skillgen flashduty-tools

//go:embed flashduty-*
var files embed.FS

// Register serves every skill through the MCP Skills extension: an entry per
// skill for skills/list and skills/get, and each of its files as a
// skill://<name>/<path> resource. The server must advertise
// mcpskills.ExtensionID in its capabilities.
func Register(server *mcp.Server) error {
	dirs, err := fs.ReadDir(files, ".")
	if err != nil {
		return err
	}
	entries := make([]*mcpskills.Skill, 0, len(dirs))
	for _, dir := range dirs {
		entry, err := register(server, dir.Name())
		if err != nil {
			return fmt.Errorf("skill %s: %w", dir.Name(), err)
		}
		entries = append(entries, entry)
	}
	return mcpskills.Add(server, entries, &mcpskills.ServerOptions{Limits: mcpskills.BaselineLimits()})
}

// register adds the files of one skill directory as resources and returns its
// catalog entry.
func register(server *mcp.Server, name string) (*mcpskills.Skill, error) {
	skillMD, err := files.ReadFile(name + "/SKILL.md")
	if err != nil {
		return nil, err
	}
	frontmatter, err := parseFrontmatter(skillMD)
	if err != nil {
		return nil, err
	}
	entry := &mcpskills.Skill{URI: "skill://" + name + "/SKILL.md", Frontmatter: frontmatter}
	var manifest []*mcpskills.Resource
	err = fs.WalkDir(files, name, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		uri := "skill://" + p
		resource := &mcp.Resource{URI: uri, Name: strings.TrimPrefix(p, name+"/"), MIMEType: "text/markdown", Size: int64(len(content))}
		if uri == entry.URI {
			resource.Description = frontmatter.Description()
		}
		text := string(content)
		server.AddResource(resource, func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: "text/markdown", Text: text}}}, nil
		})
		manifest = append(manifest, &mcpskills.Resource{URI: uri, Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(content)), Size: int64(len(content))})
		return nil
	})
	if err != nil {
		return nil, err
	}
	entry.Resources = mcpskills.StaticResources(manifest...)
	return entry, nil
}

// parseFrontmatter decodes the YAML block between the leading "---" lines of
// a SKILL.md.
func parseFrontmatter(skillMD []byte) (mcpskills.Frontmatter, error) {
	rest, ok := bytes.CutPrefix(skillMD, []byte("---\n"))
	if !ok {
		return nil, fmt.Errorf("SKILL.md does not start with YAML frontmatter")
	}
	block, _, ok := bytes.Cut(rest, []byte("\n---\n"))
	if !ok {
		return nil, fmt.Errorf("SKILL.md frontmatter is not closed")
	}
	var frontmatter mcpskills.Frontmatter
	if err := yaml.Unmarshal(block, &frontmatter); err != nil {
		return nil, err
	}
	return frontmatter, nil
}
