package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The module the tests release: a public root package, a public subpackage, and
// the internal and command packages whose names are not part of the public API.
var baseModule = map[string]string{
	"go.mod":                      "module example.com/sdk\n\ngo 1.25\n",
	"internal/version/version.go": "package version\n\nconst Version = \"0.19.1\"\n",
	"internal/config/config.go":   "package config\n\ntype Event struct {\n\tURL string\n\tAttempt int\n}\n\nfunc Unused() {}\n",
	"cmd/demo/main.go":            "package main\n\nfunc Demo() {}\n\nfunc main() {}\n",
	"option/option.go":            "package option\n\nfunc WithKey() {}\n",
	"sdk.go": `package sdk

import "example.com/sdk/internal/config"

const Code = "code"

type Event = config.Event

type Doc struct {
	ID   string
	Name string
}

func (d *Doc) Get() {}

type Reader interface {
	Read()
	Close()
}
`,
}

// TestMain drops the GIT_* variables: they would point the tests' git commands,
// the tool's and the script's at the real repository.
func TestMain(m *testing.M) {
	for _, variable := range os.Environ() {
		if name, _, _ := strings.Cut(variable, "="); strings.HasPrefix(name, "GIT_") {
			_ = os.Unsetenv(name)
		}
	}
	os.Exit(m.Run())
}

type edit struct{ file, old, new string }

var removeCode = edit{"sdk.go", `const Code = "code"`, ""}

func TestRemovedSince(t *testing.T) {
	for name, tc := range map[string]struct {
		edit edit
		want []string
	}{
		"a constant":              {removeCode, []string{"sdk.Code"}},
		"a method":                {edit{"sdk.go", "func (d *Doc) Get() {}", ""}, []string{"sdk.Doc.Get"}},
		"a field":                 {edit{"sdk.go", "\tName string\n", ""}, []string{"sdk.Doc.Name"}},
		"an interface method":     {edit{"sdk.go", "\tClose()\n", ""}, []string{"sdk.Reader.Close"}},
		"a field behind an alias": {edit{"internal/config/config.go", "\tAttempt int\n", ""}, []string{"sdk.Event.Attempt"}},
		"a subpackage function":   {edit{"option/option.go", "func WithKey() {}", ""}, []string{"option.WithKey"}},
		"an internal function":    {edit{"internal/config/config.go", "func Unused() {}", ""}, nil},
		"a command function":      {edit{"cmd/demo/main.go", "func Demo() {}", ""}, nil},
		"an added function":       {edit{"option/option.go", "func WithKey() {}", "func WithKey() {}\n\nfunc WithURL() {}"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			repo := newRepo(t, "v0.19.0")
			apply(t, repo, tc.edit)
			t.Chdir(repo)
			got, err := removedSince("v0.19.0")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("removed = %q, want %q", got, tc.want)
			}
		})
	}
}

// A comparison that cannot be made is an error, never an empty list.
func TestRemovedSinceFails(t *testing.T) {
	for name, tc := range map[string]struct {
		ref  string
		edit edit
	}{
		"an unknown ref":                  {"v9.9.9", removeCode},
		"a working tree that won't build": {"v0.19.0", edit{"sdk.go", `const Code = "code"`, "const Code = missing"}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := newRepo(t, "v0.19.0")
			apply(t, repo, tc.edit)
			t.Chdir(repo)
			if got, err := removedSince(tc.ref); err == nil {
				t.Errorf("removed = %q, want an error", got)
			}
		})
	}
}

// The release script reads what the command prints: one removed symbol a line.
func TestCommandPrintsOneRemovedSymbolPerLine(t *testing.T) {
	repo := newRepo(t, "v0.19.0")
	apply(t, repo, removeCode)
	apply(t, repo, edit{"option/option.go", "func WithKey() {}", ""})
	t.Chdir(repo)

	stdout, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	args, previous := os.Args, os.Stdout
	t.Cleanup(func() {
		os.Args, os.Stdout = args, previous
		_ = stdout.Close()
	})
	os.Args, os.Stdout = []string{"apisymbols", "v0.19.0"}, stdout
	main()

	got, err := os.ReadFile(stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	if want := "option.WithKey\nsdk.Code\n"; string(got) != want {
		t.Errorf("printed %q, want %q", got, want)
	}
}

// A git hook, like the pre-push one that runs `go test`, exports GIT_DIR. The
// tests' git commands must not write there.
func TestGitHookEnvironmentIsIgnored(t *testing.T) {
	hooked := filepath.Join(t.TempDir(), "hooked.git")
	cmd := exec.Command(os.Args[0], "-test.v", "-test.run=^TestRemovedSinceFails$/^an_unknown_ref$") //nolint:gosec // G204: this test binary
	cmd.Env = append(os.Environ(), "GIT_DIR="+hooked)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: TestRemovedSinceFails/an_unknown_ref") {
		t.Fatalf("the test run failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(hooked); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the tests wrote to GIT_DIR: %v", err)
	}
}

// newRepo is baseModule committed and tagged.
func newRepo(t *testing.T, tags ...string) string {
	t.Helper()
	repo := t.TempDir()
	for file, source := range baseModule {
		write(t, filepath.Join(repo, file), source)
	}
	commit(t, repo, tags...)
	return repo
}

func apply(t *testing.T, repo string, change edit) {
	t.Helper()
	path := filepath.Join(repo, change.file)
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), change.old) {
		t.Fatalf("%s does not hold %q", change.file, change.old)
	}
	write(t, path, strings.Replace(string(source), change.old, change.new, 1))
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// commit commits everything in dir (making it a repository), tags the commit and returns its id.
func commit(t *testing.T, dir string, tags ...string) string {
	t.Helper()
	git(t, dir, "init", "--quiet")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "--quiet", "--allow-empty", "-m", "commit")
	for _, tag := range tags {
		git(t, dir, "tag", tag)
	}
	return git(t, dir, "rev-parse", "HEAD")
}

// git runs git in dir without the machine's configuration (signing, hooks).
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...) //nolint:gosec // G204: the test's own arguments
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}
