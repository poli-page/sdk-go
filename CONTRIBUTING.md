# Contributing to `github.com/poli-page/sdk-go`

Thanks for your interest. A few short rules:

## Working method

We use **TDD**: write a failing test first, then the minimum code to pass.
Each public method has a corresponding test in `*_test.go` next to the
source.

## Commit messages

[Conventional Commits](https://www.conventionalcommits.org/):
`feat:`, `fix:`, `docs:`, `refactor:`, `test:`, `chore:`.

## Local development

```bash
go vet ./...
gofmt -l .                           # must be empty
go test -race ./...                  # unit tests (needs POLI_CONTRACT, see below)
golangci-lint run ./...              # static analysis
```

Install golangci-lint v2 once:

```bash
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2
```

## Documentation snippets

The Go snippets of the README and of the docs pages listed in
`docs_examples_test.go` come from programs under `examples/`, which that file
builds and runs against the contract's mocks. Edit the program, not the page: a
page shows the lines between `// snippet:start` and `// snippet:end`, or the
whole file. A docs page embeds the file; the README holds a copy under
`<!-- snippet: path -->`, and `go test` prints the fence it expects when the two
differ.

## API contract tests

CI also runs `contract_test.go` against the
[Poli Page API contract](https://github.com/poli-page/api-contract), pinned by
commit in `api-contract.pin`: every SDK case of `contract.json` runs
against a local mock server, and every one must pass: there is no skip list.
Without `POLI_CONTRACT` the test fails, and with it every `go test ./...`: the
unit tests above, the integration command below and the pre-push hook of
`scripts/install-hooks.sh`. Download that version's `contract.json` once and
set `export POLI_CONTRACT=<absolute path to contract.json>` in your shell.

`TestContractCensus` also compares the SDK's public methods, params and error
codes with the contract, by running the mirror's `census/census.py` at the
pinned commit. It needs Python 3.9+ (with `venv`) and the network: it downloads
the script and installs its grammars in a temporary virtualenv. `surface.map`
names the files the census reads, so list every new non-test source file of the
root package there. The API error codes live in `error_codes.go`.

`TestContractDocs` generates the reference (`scripts/extract-api`, which takes
the method, param and code names from `contract.json` and the texts from the doc
comments) and runs the mirror's `check-consumer.py docs` at the pinned commit:
every census method needs a page, an example and a line in the README, and every
API code a place on the errors page. It needs Python and the network, and in a
shallow clone it fetches the history of `HEAD` into a temporary repository.

## Integration tests

Integration tests hit the API. They are gated behind a build tag and the
`POLI_PAGE_API_KEY` env var:

```bash
export POLI_PAGE_API_KEY=pp_sandbox_...
go test -tags=integration -race -count=1 -v ./...
```

To skip integration tests on push (e.g. doc-only changes), simply run
without the `-tags=integration` flag — the default `go test` invocation
ignores them.

## Releasing

How SDK versions follow the Poli Page API's is in
[RELEASING.md](RELEASING.md#versions): the SDK shares the API's major.minor,
and a release must pass the API contract of that major.minor.

Releases are **manual**: nothing publishes until you push a tag. The Go
module system is its own registry: pushing a `vX.Y.Z` tag to the repo
publishes the module. `proxy.golang.org` picks it up within minutes;
`sum.golang.org` records the checksum for transparency. The Release workflow
(`.github/workflows/release.yml`) then checks the pushed tag against
`internal/version.Version`, `CHANGELOG.md` and the pinned API contract; it
cannot hold the tag back, so run `scripts/release.sh` first. When those checks
pass, the workflow creates the GitHub Release for the tag, with the
`CHANGELOG.md` section as its notes (`-` tags are marked prerelease).

1. Check the `Version` constant in `internal/version/version.go`. `main`
   already carries the next release: the first change listed under
   `[Unreleased]` bumps it, and `go test` fails until it does.
2. Move `[Unreleased]` to `[X.Y.Z] - YYYY-MM-DD` in `CHANGELOG.md`.
3. If a MAJOR bump, add a section to `MIGRATION.md`.
4. Open a pull request titled `chore(release): vX.Y.Z`, merge it once CI is
   green, then pull `main`.
5. Run the pre-flight verification locally (`scripts/release.sh --dry-run vX.Y.Z`
   does all of it, with the contract version CI pins, and refuses a tag
   whose major.minor differs from that contract's, or one that removes a
   public symbol without a major bump (before 1.0, a minor one), see
   `scripts/check-contract-version.sh`):
   ```bash
   go vet ./...
   gofmt -l .
   golangci-lint run ./...
   POLI_CONTRACT=<path to contract.json> go test -race -count=1 ./...
   (cd docs && npm ci && npm run build)
   ```
6. Tag locally: `git tag vX.Y.Z`.
7. Push the tag when you're ready: `git push origin vX.Y.Z`.
8. Watch the Release workflow: it creates the GitHub Release. There are no
   binary artifacts to attach — the module is the artifact.

### Stable vs. prerelease channels

Go modules use semver prerelease tags natively. `go get` ignores them by
default; users opt in by pinning explicitly.

#### Cutting a prerelease

1. Bump `internal/version.Version` to e.g. `2.0.0-rc.1`.
2. Move `[Unreleased]` → `[2.0.0-rc.1] - YYYY-MM-DD` in `CHANGELOG.md`.
3. Merge it as `chore(release): v2.0.0-rc.1` through a pull request, then pull `main`.
4. Tag and push: `git tag v2.0.0-rc.1 && git push origin v2.0.0-rc.1`.

Users opt in by pin:

```bash
go get github.com/poli-page/sdk-go@v2.0.0-rc.1
```

#### Promoting a prerelease to stable

When the prerelease is ready, cut a stable release at the same semver
minus the suffix:

1. Bump `internal/version.Version` to `2.0.0` (drop the suffix).
2. Move the prerelease entries in `CHANGELOG.md` under `[2.0.0] - YYYY-MM-DD`.
3. Merge that through a pull request, pull `main`, and tag: `git tag v2.0.0 && git push origin v2.0.0`.

Stable and prerelease tags must never point at the same commit — once a
prerelease is promoted, the next prerelease starts a new pre-suffix
sequence (e.g. `2.1.0-beta.0`).
