## Contributing

[fork]: https://github.com/github/flashduty-mcp-server/fork
[pr]: https://github.com/github/flashduty-mcp-server/compare
[style]: https://github.com/github/flashduty-mcp-server/blob/main/.golangci.yml

Hi there! We're thrilled that you'd like to contribute to this project. Your help is essential for keeping it great.

Contributions to this project are [released](https://help.github.com/articles/github-terms-of-service/#6-contributions-under-repository-license) to the public under the [project's open source license](LICENSE).

Please note that this project is released with a [Contributor Code of Conduct](CODE_OF_CONDUCT.md). By participating in this project you agree to abide by its terms.

## Prerequisites for running and testing code

These are one time installations required to be able to test your changes locally as part of the pull request (PR) submission process.

1. install Go [through download](https://go.dev/doc/install) | [through Homebrew](https://formulae.brew.sh/formula/go)
1. [install golangci-lint v2](https://golangci-lint.run/welcome/install/#local-installation)

## Submitting a pull request

> **Important**: Please open your pull request against the `next` branch, not `main`. The `next` branch is where we integrate new features and changes before they are merged to `main`.

1. [Fork][fork] and clone the repository
1. Make sure the tests pass on your machine: `go test -v ./...`
1. Make sure linter passes on your machine: `golangci-lint run`
1. Create a new branch: `git checkout -b my-branch-name`
1. Make your change, add tests, and make sure the tests and linter still pass
1. Push to your fork and [submit a pull request][pr] targeting the `next` branch
1. Pat yourself on the back and wait for your pull request to be reviewed and merged.

Here are a few things you can do that will increase the likelihood of your pull request being accepted:

- Follow the [style guide][style].
- Write tests.
- Keep your change as focused as possible. If there are multiple changes you would like to make that are not dependent upon each other, consider submitting them as separate pull requests.
- Write a [good commit message](http://tbaggery.com/2008/04/19/a-note-about-git-commit-messages.html).

## Agent Skill Maintenance & Release Channels

`skills/flashduty-mcp/` is the canonical `flashduty-mcp` agent skill (embedded in the server binary for the MCP Skills extension `io.modelcontextprotocol/skills` and distributed for file-based clients). After adding or changing tools or toolsets, regenerate and test:

```bash
go generate ./skills
go test ./...
```

Pushing a semver tag (`vX.Y.Z`) runs `.github/workflows/goreleaser.yml` and `.github/workflows/docker-publish.yml` to publish across public channels:

- **GitHub Releases**: multi-platform binaries, `checksums.txt`, signed attestations, and `flashduty-mcp-skill-vX.Y.Z.zip` (created as draft; promote once ready).
- **Container image**: `registry.flashduty.com/public/flashduty-mcp-server` (`vX.Y.Z`, `X.Y.Z`, `latest`, cosign-signed).
- **MCP Skills extension (`skills/list`)**: embedded in the binary and container image automatically.
- **`npx skills`**: `npx skills add flashcatcloud/flashduty-mcp-server` reads `skills/flashduty-mcp/` from `main`.
- **ClawHub / SkillHub / WorkBuddy**: when `CLAWHUB_TOKEN` is configured, `goreleaser.yml` runs `clawhub skill publish` (`slug: flashduty-mcp`), which is indexed by upstream ClawHub and domestic mirrors such as Tencent SkillHub / WorkBuddy; users can also import `flashduty-mcp-skill-vX.Y.Z.zip` directly.
- **Official MCP Registry**: on stable `vX.Y.Z` tags (or manual `workflow_dispatch`), `.github/workflows/mcp-registry.yml` stamps the release version into `server.json` and publishes `io.github.flashcatcloud/flashduty-mcp-server` via `mcp-publisher` using GitHub Actions OIDC.

## Resources

- [How to Contribute to Open Source](https://opensource.guide/how-to-contribute/)
- [Using Pull Requests](https://help.github.com/articles/about-pull-requests/)
- [GitHub Help](https://help.github.com)
