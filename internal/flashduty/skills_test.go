package flashduty

import (
	"context"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"testing"
	"time"

	mcpskills "github.com/modelcontextprotocol/go-sdk/extensions/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/flashcatcloud/flashduty-mcp-server/pkg/translations"
)

// TestSkills_ServedOverMCP lists, gets and reads the skill over the stdio
// server and the stateless HTTP server, checks that the catalog holds exactly
// one skill, flashduty-mcp, checks each file against the digest and size the
// catalog publishes, and checks that the catalog holds exactly the files of
// the repository's skills directory.
func TestSkills_ServedOverMCP(t *testing.T) {
	t.Parallel()

	want := map[string][]byte{} // skill:// URI -> file content
	skillsDir := os.DirFS("../../skills")
	require.NoError(t, fs.WalkDir(skillsDir, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Dir(p) == "." {
			return err // top-level files are the Go package, not skills
		}
		content, err := fs.ReadFile(skillsDir, p)
		want["skill://"+p] = content
		return err
	}))
	require.NotEmpty(t, want)

	connect := map[string]func(t *testing.T, client *mcp.Client) *mcp.ClientSession{
		"stdio": func(t *testing.T, client *mcp.Client) *mcp.ClientSession {
			server, err := NewMCPServer(FlashdutyConfig{Version: "test", EnabledToolsets: []string{"fields"}, ReadOnly: true})
			require.NoError(t, err)
			serverTransport, clientTransport := mcp.NewInMemoryTransports()
			_, err = server.Connect(context.Background(), serverTransport, nil)
			require.NoError(t, err)
			session, err := client.Connect(context.Background(), clientTransport, nil)
			require.NoError(t, err)
			return session
		},
		"http": func(t *testing.T, client *mcp.Client) *mcp.ClientSession {
			handler, err := newHTTPHandler(HTTPServerConfig{Version: "test"}, translations.NullTranslationHelper, slog.New(slog.NewTextHandler(io.Discard, nil)))
			require.NoError(t, err)
			srv := httptest.NewServer(handler)
			t.Cleanup(srv.Close)
			session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
				Endpoint:   srv.URL + "/mcp?toolsets=fields&read_only=true",
				HTTPClient: &http.Client{Transport: headerTransport{"Authorization": "Bearer test-key"}},
			}, nil)
			require.NoError(t, err)
			return session
		},
	}

	for name, dial := range connect {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			client := mcp.NewClient(&mcp.Implementation{Name: "skills-test", Version: "1"}, nil)
			require.NoError(t, mcpskills.AddMethods(client))
			session := dial(t, client)
			defer func() { _ = session.Close() }()
			require.Contains(t, session.InitializeResult().Capabilities.Extensions, mcpskills.ExtensionID)

			got := map[string][]byte{}
			var listedURIs []string
			for listed, err := range mcpskills.List(ctx, session, nil, nil) {
				require.NoError(t, err)
				listedURIs = append(listedURIs, listed.URI)
				res, err := mcpskills.Get(ctx, session, &mcpskills.GetSkillParams{URI: listed.URI})
				require.NoError(t, err)
				// Hosts render the description into an XML-tagged skill
				// catalog and reject one containing angle brackets.
				require.NotContains(t, res.Skill.Frontmatter.Description(), "<", listed.URI)
				require.NotContains(t, res.Skill.Frontmatter.Description(), ">", listed.URI)
				manifest, static := res.Skill.Resources.List()
				require.True(t, static, listed.URI)
				for _, r := range manifest {
					read, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: r.URI})
					require.NoError(t, err)
					require.Len(t, read.Contents, 1)
					content := []byte(read.Contents[0].Text)
					require.NoError(t, mcpskills.VerifyResource(res.Skill, r.URI, content))
					if r.URI == res.Skill.URI {
						require.NoError(t, mcpskills.VerifySkillMD(res.Skill, content))
					}
					got[r.URI] = content
				}
			}
			require.Equal(t, []string{"skill://flashduty-mcp/SKILL.md"}, listedURIs)
			require.Equal(t, want, got)
		})
	}
}
