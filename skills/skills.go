// Package skills holds the flashduty-mcp agent skill: a SKILL.md router and
// its reference cards. The directory is used as-is by skills installers and
// served over MCP by Register.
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

//go:generate go run ../internal/skillgen

// name is the skill's directory and the name in its frontmatter.
const name = "flashduty-mcp"

//go:embed flashduty-mcp
var files embed.FS

// Register serves the skill through the MCP Skills extension: a catalog entry
// for skills/list and skills/get, and each of its files as a
// skill://flashduty-mcp/<path> resource. The server must advertise
// mcpskills.ExtensionID in its capabilities.
func Register(server *mcp.Server) error {
	skillMD, err := files.ReadFile(name + "/SKILL.md")
	if err != nil {
		return err
	}
	frontmatter, err := parseFrontmatter(skillMD)
	if err != nil {
		return fmt.Errorf("skill %s: %w", name, err)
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
		return fmt.Errorf("skill %s: %w", name, err)
	}
	entry.Resources = mcpskills.StaticResources(manifest...)
	return mcpskills.Add(server, []*mcpskills.Skill{entry}, &mcpskills.ServerOptions{Limits: mcpskills.BaselineLimits()})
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
