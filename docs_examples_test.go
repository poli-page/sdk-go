package polipage_test

// The Go snippets of the README and of the docs pages are files under examples/: a docs page
// embeds its file, the README holds a copy that is checked here, and every example program is
// built and run against the contract's mocks.
//
// A page shows the lines of its file between `// snippet:start` and `// snippet:end` (several
// such regions follow one another), or the whole file when it has none. Snippet.astro in
// docs/src/components applies the same rule.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// snippetPages are the pages that hold no SDK-language fence of their own.
var snippetPages = []string{
	"README.md",
	"docs/src/content/docs/concepts/authentication.mdx",
	"docs/src/content/docs/concepts/configuration.mdx",
	"docs/src/content/docs/concepts/output-handling.mdx",
	"docs/src/content/docs/concepts/render-modes.mdx",
	"docs/src/content/docs/getting-started/install.mdx",
	"docs/src/content/docs/getting-started/quick-start.mdx",
	"docs/src/content/docs/production/cancellation.mdx",
	"docs/src/content/docs/production/errors.mdx",
	"docs/src/content/docs/production/observability.mdx",
	"docs/src/content/docs/production/retries-and-idempotency.mdx",
}

// fenceAllowList is every line a bash, json or yaml fence of those pages may hold.
var fenceAllowList = map[string][]string{
	"bash": {
		"go get github.com/poli-page/sdk-go",
		"go get github.com/poli-page/sdk-go@latest",
		"go run ./cmd/demo",
		"# or remote-only, no checkout:",
		"go run github.com/poli-page/sdk-go/cmd/demo@latest",
		"export POLI_PAGE_API_KEY=pp_sandbox_x # replace with your key",
	},
	"json": nil,
	"yaml": nil,
}

var (
	snippetRegion = regexp.MustCompile(`(?ms)^[ \t]*// snippet:start\n(.*?)^[ \t]*// snippet:end$`)
	readmeMarker  = regexp.MustCompile(`^<!-- snippet: (examples/\S+\.go) -->$`)
	mdxImport     = regexp.MustCompile(`(?m)^import (\w+) from '@(examples/[^']+\.go)\?raw';$`)
	mdxEmbed      = regexp.MustCompile(`<Snippet code=\{(\w+)\} />`)
	documentID    = regexp.MustCompile(`[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}`)
)

// leadingTabs counts the tabs that indent line.
func leadingTabs(line string) int {
	return len(line) - len(strings.TrimLeft(line, "\t"))
}

// dedent removes the indentation every non-empty line of block shares.
func dedent(block string) string {
	lines := strings.Split(block, "\n")
	shared := -1
	for _, line := range lines {
		if line != "" && (shared < 0 || leadingTabs(line) < shared) {
			shared = leadingTabs(line)
		}
	}
	for i, line := range lines {
		if line != "" {
			lines[i] = line[shared:]
		}
	}
	return strings.Join(lines, "\n")
}

// snippetOf is what a page shows of an example file.
func snippetOf(source string) string {
	var shown strings.Builder
	for _, region := range snippetRegion.FindAllStringSubmatch(source, -1) {
		shown.WriteString(dedent(region[1]))
	}
	if shown.Len() == 0 {
		shown.WriteString(source)
	}
	return strings.TrimRight(shown.String(), "\n")
}

// readmeCopy is a snippet as the README holds it: indented with four spaces.
func readmeCopy(snippet string) string {
	lines := strings.Split(snippet, "\n")
	for i, line := range lines {
		tabs := leadingTabs(line)
		lines[i] = strings.Repeat("    ", tabs) + line[tabs:]
	}
	return strings.Join(lines, "\n")
}

type codeFence struct {
	lang   string
	body   string
	line   int
	before string // the last non-blank line above the fence
}

func codeFences(page string) []codeFence {
	var fences []codeFence
	var open *codeFence
	var closing, before string
	var body []string
	for i, line := range strings.Split(page, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case open != nil && trimmed == closing:
			open.body = strings.Join(body, "\n")
			fences = append(fences, *open)
			open, body = nil, nil
		case open != nil:
			body = append(body, line)
		case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
			info := strings.TrimLeft(trimmed, trimmed[:1])
			closing = trimmed[:len(trimmed)-len(info)]
			lang, _, _ := strings.Cut(strings.TrimSpace(info), " ")
			open = &codeFence{lang: lang, line: i + 1, before: before}
		}
		if trimmed != "" {
			before = trimmed
		}
	}
	return fences
}

// readPaired reads an example file and refuses a snippet marker that opens or closes no
// region: the page would show the marker, or drop the code after it.
func readPaired(read func(string) (string, error), path string) (string, error) {
	source, err := read(path)
	if err == nil && strings.Count(source, "// snippet:") != 2*len(snippetRegion.FindAllString(source, -1)) {
		err = fmt.Errorf("%s has a snippet marker without its pair", path)
	}
	return source, err
}

// checkPage returns what is wrong with a page, and the example files it shows. read returns
// the content of an example file.
func checkPage(name, content string, read func(string) (string, error)) (problems, shown []string) {
	report := func(format string, args ...any) {
		problems = append(problems, name+": "+fmt.Sprintf(format, args...))
	}
	isMDX := strings.HasSuffix(name, ".mdx")
	for _, f := range codeFences(content) {
		allowed, linted := fenceAllowList[f.lang]
		marker := readmeMarker.FindStringSubmatch(f.before)
		switch {
		case f.lang == "go" && !isMDX && marker != nil:
			shown = append(shown, marker[1])
			source, err := readPaired(read, marker[1])
			if err != nil {
				report("line %d: %v", f.line, err)
			} else if want := readmeCopy(snippetOf(source)); f.body != want {
				report("line %d: the fence differs from %s, it must be:\n%s", f.line, marker[1], want)
			}
		case linted:
			for _, line := range strings.Split(f.body, "\n") {
				if line = strings.TrimSpace(line); line != "" && !slices.Contains(allowed, line) {
					report("line %d: %q is not on the %s allow list", f.line, line, f.lang)
				}
			}
		case f.lang != "text":
			report("line %d: inline %q fence: move the code to a file under examples/", f.line, f.lang)
		}
	}
	if !isMDX {
		return problems, shown
	}
	imported := map[string]string{}
	for _, m := range mdxImport.FindAllStringSubmatch(content, -1) {
		imported[m[1]] = m[2]
	}
	embedded := map[string]bool{}
	for _, m := range mdxEmbed.FindAllStringSubmatch(content, -1) {
		embedded[m[1]] = true
		if imported[m[1]] == "" {
			report("<Snippet code={%s} /> has no import of an example file", m[1])
		}
	}
	for variable, file := range imported {
		if !embedded[variable] {
			report("%s is imported and never embedded", file)
		}
		if _, err := readPaired(read, file); err != nil {
			report("%v", err)
		}
		shown = append(shown, file)
	}
	return problems, shown
}

func readExample(path string) (string, error) {
	content, err := os.ReadFile(path)
	return string(content), err
}

func TestDocsSnippetRules(t *testing.T) {
	t.Parallel()
	const source = "package main\n\nfunc main() {\n\t// snippet:start\n\tif ok {\n\t\trun()\n\t}\n\t// snippet:end\n}\n"
	files := map[string]string{
		"examples/a/main.go":          source,
		"examples/unclosed/main.go":   "// snippet:start\nrun()\n",
		"examples/half/main.go":       source + "// snippet:start\nrun()\n",
		"examples/misspelled/main.go": "// snippet:start\nrun()\n// snippet:end \n",
	}
	read := func(path string) (string, error) {
		content, ok := files[path]
		if !ok {
			return "", os.ErrNotExist
		}
		return content, nil
	}
	const marker = "<!-- snippet: examples/a/main.go -->\n"
	const imports = "import a from '@examples/a/main.go?raw';\n"
	embed := func(file string) string {
		return "import a from '@" + file + "?raw';\n<Snippet code={a} />\n"
	}
	for name, tc := range map[string]struct {
		page, content string
		want          string // a part of the only problem, "" for none
	}{
		"a README copy":               {"README.md", marker + "```go\nif ok {\n    run()\n}\n```\n", ""},
		"a drifted README copy":       {"README.md", marker + "```go\nif ok {\n    walk()\n}\n```\n", "differs from"},
		"a README fence of its own":   {"README.md", "```go\nrun()\n```\n", `inline "go" fence`},
		"a README marker of no file":  {"README.md", "<!-- snippet: examples/b/main.go -->\n```go\nrun()\n```\n", "not exist"},
		"an embed":                    {"a.mdx", imports + "<Snippet code={a} />\n", ""},
		"an mdx fence":                {"a.mdx", marker + "```go\nrun()\n```\n", `inline "go" fence`},
		"an embed without its import": {"a.mdx", "<Snippet code={a} />\n", "no import"},
		"an unused import":            {"a.mdx", imports, "never embedded"},
		"another spelling of go":      {"a.mdx", "```golang\nrun()\n```\n", `inline "golang" fence`},
		"a fence with no language":    {"a.mdx", "~~~\nrun()\n~~~\n", `inline "" fence`},
		"a text fence":                {"a.mdx", "```text\nanything\n```\n", ""},
		"a listed command":            {"a.mdx", "```bash\ngo run ./cmd/demo\n```\n", ""},
		"an unlisted command":         {"a.mdx", "```bash\ngo install ./...\n```\n", "not on the bash allow list"},
		"an unlisted yaml line":       {"a.mdx", "```yaml\nkey: value\n```\n", "not on the yaml allow list"},
		"an unclosed region":          {"a.mdx", embed("examples/unclosed/main.go"), "without its pair"},
		"a region left open":          {"a.mdx", embed("examples/half/main.go"), "without its pair"},
		"a misspelled end marker":     {"a.mdx", embed("examples/misspelled/main.go"), "without its pair"},
		"a README copy of an unclosed region": {
			"README.md", "<!-- snippet: examples/unclosed/main.go -->\n```go\nrun()\n```\n", "without its pair",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			problems, _ := checkPage(tc.page, tc.content, read)
			switch {
			case tc.want == "" && len(problems) != 0:
				t.Errorf("problems = %q, want none", problems)
			case tc.want != "" && (len(problems) != 1 || !strings.Contains(problems[0], tc.want)):
				t.Errorf("problems = %q, want one with %q", problems, tc.want)
			}
		})
	}
}

func TestDocsSnippets(t *testing.T) {
	t.Parallel()
	var shown []string
	for _, page := range snippetPages {
		content, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		problems, files := checkPage(page, string(content), readExample)
		for _, problem := range problems {
			t.Error(problem)
		}
		shown = append(shown, files...)
	}
	files, err := filepath.Glob("examples/docs/*/main.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if !slices.Contains(shown, filepath.ToSlash(file)) {
			t.Errorf("%s is shown by no page", file)
		}
	}
}

// exampleMockFile is added to each example program as it is built: every connection of the
// default transport, which the SDK clones, goes in clear to the mock.
const exampleMockFile = `package main

import (
	"context"
	"net"
	"net/http"
	"os"
)

func init() {
	dial := func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, os.Getenv("EXAMPLE_MOCK_ADDR"))
	}
	t := http.DefaultTransport.(*http.Transport)
	t.Proxy, t.DialContext, t.DialTLSContext = nil, dial, dial
}
`

// startExampleMock answers each route with what the contract's successful cases answer on it.
func startExampleMock(t *testing.T, contract *contractFile) *mockServer {
	t.Helper()
	answers := map[string]mockStep{}
	for i, raw := range contract.Cases {
		var head caseHeader
		if err := json.Unmarshal(raw, &head); err != nil {
			t.Fatalf("cases[%d]: %v", i, err)
		}
		if head.Kind != "sdk" || !strings.HasSuffix(head.ID, ".ok") {
			continue
		}
		c, err := decodeSdkCase(raw)
		if err != nil {
			t.Fatalf("%s: %v", head.ID, err)
		}
		for n, request := range c.Expect.Requests[:min(len(c.Expect.Requests), len(c.Responses))] {
			path, _, _ := strings.Cut(fmt.Sprint(request["path"]), "?")
			if strings.HasPrefix(path, "/storage/") {
				path = "/storage/{file}"
			}
			pattern := fmt.Sprint(request["method"]) + " " + documentID.ReplaceAllString(path, "{id}")
			if _, ok := answers[pattern]; !ok && c.Responses[n].Status < 300 {
				answers[pattern] = c.Responses[n]
			}
		}
	}

	m := &mockServer{}
	mux := http.NewServeMux()
	for pattern, step := range answers {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			isStorage := strings.HasPrefix(r.URL.Path, "/storage/")
			if got := r.Header.Get("Authorization"); !isStorage && got != "Bearer "+contractTestAPIKey {
				m.problem("%s %s: Authorization %q", r.Method, r.URL.Path, got)
			}
			if err := m.answer(w, step); err != nil {
				m.problem("%s %s: %v", r.Method, r.URL.Path, err)
			}
		})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		m.problem("%s %s: no successful case of the contract answers it", r.Method, r.URL.Path)
		http.NotFound(w, r)
	})
	m.srv = httptest.NewServer(mux)
	t.Cleanup(m.srv.Close)
	return m
}

// buildExamples builds every program into one folder, with exampleMockFile added to each.
func buildExamples(t *testing.T, programs []string) string {
	t.Helper()
	tmp := t.TempDir()
	mockFile := filepath.Join(tmp, "mock.go")
	if err := os.WriteFile(mockFile, []byte(exampleMockFile), 0o600); err != nil {
		t.Fatal(err)
	}
	replace := map[string]string{}
	var packages []string
	for _, program := range programs {
		dir, err := filepath.Abs(filepath.Dir(program))
		if err != nil {
			t.Fatal(err)
		}
		replace[filepath.Join(dir, "zz_mock.go")] = mockFile
		packages = append(packages, "./"+filepath.ToSlash(filepath.Dir(program)))
	}
	overlay, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		t.Fatal(err)
	}
	overlayFile := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlayFile, overlay, 0o600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(tmp, "bin") + string(filepath.Separator)
	args := append([]string{"build", "-overlay", overlayFile, "-o", bin}, packages...)
	if out, err := exec.Command("go", args...).CombinedOutput(); err != nil { //nolint:gosec // G204: the go tool on this repo's own examples
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func TestExamplesRunAgainstTheContractMocks(t *testing.T) {
	mock := startExampleMock(t, requireContract(t))
	var programs []string
	for _, pattern := range []string{"examples/*/main.go", "examples/docs/*/main.go"} {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		programs = append(programs, matches...)
	}
	bin := buildExamples(t, programs)

	built := map[string]bool{}
	for _, program := range programs {
		name := filepath.Base(filepath.Dir(program))
		if built[name] {
			t.Fatalf("two example folders are named %s: one binary would replace the other", name)
		}
		built[name] = true
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		t.Run(filepath.ToSlash(filepath.Dir(program)), func(t *testing.T) {
			dir := t.TempDir()
			// The verify examples read this file.
			if err := os.WriteFile(filepath.Join(dir, "invoice.pdf"), []byte("%PDF-1.7\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), contractCaseTimeout)
			defer cancel()
			seen := len(mock.serverProblems())
			cmd := exec.CommandContext(ctx, bin+name) //nolint:gosec // G204: a program this test has just built
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"POLI_PAGE_API_KEY="+contractTestAPIKey,
				"EXAMPLE_MOCK_ADDR="+mock.srv.Listener.Addr().String())
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%v\n%s", err, out)
			}
			for _, problem := range mock.serverProblems()[seen:] {
				t.Error(problem)
			}
		})
	}
}

// The cancellation page's deadline covers the render and then the PDF download, which the SDK
// reports with different codes: its example takes both as a timeout.
func TestDeadlineExampleTimesOutInBothPhases(t *testing.T) {
	const program = "examples/docs/cancellation-deadline/main.go"
	bin := filepath.Join(buildExamples(t, []string{program}), filepath.Base(filepath.Dir(program)))
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	contract := requireContract(t)
	for phase, stalled := range map[string]string{"render": "/v1/", "download": "/storage/"} {
		t.Run(phase, func(t *testing.T) {
			t.Parallel() // each phase waits for the example's own deadline
			mock := startExampleMock(t, contract)
			front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.HasPrefix(r.URL.Path, stalled) {
					mock.srv.Config.Handler.ServeHTTP(w, r)
					return
				}
				// The request's context ends with the connection only once its body is read.
				_, _ = io.Copy(io.Discard, r.Body)
				<-r.Context().Done()
			}))
			t.Cleanup(front.Close)
			ctx, cancel := context.WithTimeout(context.Background(), contractCaseTimeout)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin) //nolint:gosec // G204: a program this test has just built
			cmd.Env = append(os.Environ(),
				"POLI_PAGE_API_KEY="+contractTestAPIKey,
				"EXAMPLE_MOCK_ADDR="+front.Listener.Addr().String())
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.HasSuffix(strings.TrimSpace(string(out)), " timeout") {
				t.Errorf("err = %v, want the example to log timeout and exit 0\n%s", err, out)
			}
			for _, problem := range mock.serverProblems() {
				t.Error(problem)
			}
		})
	}
}
