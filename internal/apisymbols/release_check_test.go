package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// scripts/check-contract-version.sh over a module that removed a public constant.
// Which symbols count is TestRemovedSince's.
func TestReleaseCheckRefusesARemovedPublicSymbol(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the release scripts run on Linux and macOS")
	}
	for name, tc := range map[string]struct {
		released []string // tags on the unedited module; nil is v0.19.0
		version  string   // the script's argument; "" passes none, so it reads version.go (0.19.1)
		kept     bool     // nothing is removed
		shallow  bool     // run in a clone without tags, like the Release workflow's checkout
		refused  string   // what the refusal says; "" when the release passes
	}{
		"a patch":                      {refused: "since v0.19.0 without a major bump (before 1.0, a minor one):\nsdk.Code"},
		"a patch that removes nothing": {kept: true},
		"a minor bump before 1.0":      {version: "v0.20.0"},
		"a minor bump after 1.0":       {released: []string{"v1.2.0"}, version: "v1.3.0", refused: "sdk.Code"},
		"a major bump":                 {released: []string{"v1.2.0"}, version: "v2.0.0"},
		"a shallow clone":              {version: "v0.19.1", shallow: true, refused: "sdk.Code"},
		"no release below this one":    {released: []string{"v0.30.0"}, refused: "no release below v0.19.1"},
		"the highest stable one below": {
			released: []string{"v0.9.0", "v0.19.0", "v0.19.1-rc.1", "v0.30.0"},
			version:  "0.19.1-rc.2", refused: "since v0.19.0",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if tc.released == nil {
				tc.released = []string{"v0.19.0"}
			}
			repo := newRepo(t, tc.released...)
			for _, file := range []string{"scripts/check-contract-version.sh", "internal/apisymbols/main.go"} {
				source, err := os.ReadFile(filepath.Join("../..", file))
				if err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(repo, file), string(source))
			}

			version := tc.version
			if version == "" {
				version = "0.19.1"
			}
			// The contract the release must match: a commit tagged with its major.minor.
			contract := t.TempDir()
			parts := strings.SplitN(strings.TrimPrefix(version, "v"), ".", 3)
			sha := commit(t, contract, "v"+parts[0]+"."+parts[1]+".0")
			write(t, filepath.Join(repo, "api-contract.pin"), sha+" v0.0.0\n")

			if tc.shallow {
				// The tool and the pin are in HEAD, one commit past the tag.
				commit(t, repo)
				clone := filepath.Join(t.TempDir(), "clone")
				git(t, repo, "clone", "--quiet", "--depth=1", "--no-tags", "file://"+repo, clone)
				repo = clone
			} else {
				git(t, repo, "remote", "add", "origin", repo)
			}
			if !tc.kept {
				apply(t, repo, removeCode)
			}

			args := []string{"scripts/check-contract-version.sh"}
			if tc.version != "" {
				args = append(args, tc.version)
			}
			cmd := exec.Command("bash", args...) //nolint:gosec // G204: the repository's script
			cmd.Dir = repo
			cmd.Env = append(os.Environ(), "API_CONTRACT_REMOTE="+contract)
			out, err := cmd.CombinedOutput()

			switch {
			case tc.refused == "" && err != nil:
				t.Errorf("release refused: %v\n%s", err, out)
			case tc.refused != "" && err == nil:
				t.Errorf("release passed, want it refused: %q\n%s", tc.refused, out)
			case tc.refused != "" && !strings.Contains(string(out), tc.refused):
				t.Errorf("output does not say %q:\n%s", tc.refused, out)
			}
		})
	}
}
