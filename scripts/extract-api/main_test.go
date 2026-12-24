package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// testContract is a cut-down contract.json: the extractor reads it against the real sources.
const testContract = `{
  "sdkMethods": [
    {"method": "render.pdfStream", "route": "POST /v1/render", "params": [
      {"name": "project", "required": true}, {"name": "locale", "required": false}]},
    {"method": "documents.thumbnails", "route": "POST /v1/documents/:id/thumbnails", "params": [
      {"name": "id", "required": true}, {"name": "thumbnails", "required": false}]},
    {"method": "documents.delete", "route": "DELETE /v1/documents/:id", "params": [{"name": "id", "required": true}]},
    {"method": "documents.verify", "route": "POST /v1/integrity/verify", "params": [{"name": "sha256", "required": true}]},
    {"method": "auth.whoami", "route": "GET /v1/me", "params": []}
  ],
  "localHelpers": ["documents.verifyFile"],
  "errors": [
    {"method": "POST", "route": "/v1/render", "status": 400, "code": "VALIDATION_ERROR"},
    {"method": "DELETE", "route": "/v1/documents/:id", "status": 403, "code": "ENVIRONMENT_PROTECTED"},
    {"method": "DELETE", "route": "/v1/documents/:id", "status": 500, "code": "INTERNAL_ERROR"},
    {"method": "POST", "route": "/v1/integrity/verify", "status": 401, "code": "INVALID_API_KEY"}
  ],
  "routes": [
    {"method": "POST", "path": "/v1/render", "responses": [{"status": 200, "body": {"kind": "json"}}]},
    {"method": "POST", "path": "/v1/documents/:id/thumbnails", "responses": [{"status": 200, "body": {"kind": "json"}}]},
    {"method": "DELETE", "path": "/v1/documents/:id", "responses": [{"status": 204, "body": {"kind": "empty"}}]},
    {"method": "POST", "path": "/v1/integrity/verify", "responses": [{"status": 200, "body": {"kind": "json"}}]},
    {"method": "GET", "path": "/v1/me", "responses": [{"status": 200, "body": {"kind": "json"}}]}
  ],
  "policy": {
    "apiCodes": {"VALIDATION_ERROR": 400, "INVALID_API_KEY": 401, "ENVIRONMENT_PROTECTED": 403, "INTERNAL_ERROR": 500},
    "sdkErrors": {"network_error": {}, "timeout": {}}
  },
  "reservedCodes": {"PROJECT_ACCESS_REQUIRES_PRO": 403}
}`

// build runs the extractor's model on testContract, with one text of it replaced.
func build(t *testing.T, old, replacement string) (*model, error) {
	t.Helper()
	var c contract
	if err := json.Unmarshal([]byte(strings.Replace(testContract, old, replacement, 1)), &c); err != nil {
		t.Fatal(err)
	}
	return buildModel("../..", &c)
}

func TestBuildModelMethods(t *testing.T) {
	m, err := build(t, "", "")
	if err != nil {
		t.Fatal(err)
	}
	// Every method makes a request, so each one can fail these ways, whether or not
	// the census lists the code for its route (it does INTERNAL_ERROR for the delete).
	sent := []string{"INTERNAL_ERROR", "aborted", "invalid_options", "network_error", "timeout"}
	tests := []struct {
		name, slug, example string
		params, codes       []string
	}{
		{"Render.PDFStream", "render-pdf-stream", "render-pdf-stream",
			[]string{"ctx", "in.Project", "in.Locale", "opts"},
			[]string{"VALIDATION_ERROR", "PROJECT_REQUIRED_FOR_DOCUMENT", "DOWNLOAD_FAILED", "invalid_response"}},
		{"Documents.Thumbnails", "documents-thumbnails", "documents-thumbnails",
			[]string{"ctx", "id", "options", "opts"}, []string{"invalid_response"}},
		{"Documents.Delete", "documents-delete", "documents-delete",
			[]string{"ctx", "id", "opts"}, []string{"ENVIRONMENT_PROTECTED"}},
		{"Documents.Verify", "documents-verify", "documents-verify",
			[]string{"ctx", "sha256", "opts"}, []string{"INVALID_API_KEY", "invalid_response"}},
		{"Auth.Whoami", "auth-whoami", "auth-whoami",
			[]string{"ctx", "opts"}, []string{"invalid_response"}},
		{"Documents.VerifyFile", "documents-verify-file", "documents-verify",
			[]string{"ctx", "path", "opts"}, []string{"INVALID_API_KEY", "invalid_response", "io_error"}},
		{"RenderToFile", "render-to-file", "render-to-file",
			[]string{"ctx", "c", "in", "path"},
			[]string{"VALIDATION_ERROR", "PROJECT_REQUIRED_FOR_DOCUMENT", "DOWNLOAD_FAILED", "invalid_response", "io_error"}},
	}
	if len(m.methods) != len(tests) {
		t.Fatalf("%d methods, want %d", len(m.methods), len(tests))
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := m.methods[i]
			if got.name != tt.name || got.slug != tt.slug || got.example != tt.example {
				t.Errorf("method = %s %s %s, want %s %s %s", got.name, got.slug, got.example, tt.name, tt.slug, tt.example)
			}
			var params, codes []string
			for _, p := range got.params {
				params = append(params, p.Name)
				if p.Description == "" {
					t.Errorf("param %s has no description", p.Name)
				}
			}
			for _, e := range got.errors {
				codes = append(codes, e.Code)
				if e.When == "" {
					t.Errorf("code %s has no text", e.Code)
				}
			}
			if !slices.Equal(params, tt.params) {
				t.Errorf("params = %v, want %v", params, tt.params)
			}
			want := slices.Concat(tt.codes, sent)
			slices.Sort(codes)
			slices.Sort(want)
			if !slices.Equal(codes, want) {
				t.Errorf("codes = %v, want %v", codes, want)
			}
		})
	}
}

// A name of the contract that the SDK does not have stops the extraction.
func TestBuildModelUnknownName(t *testing.T) {
	tests := []struct{ name, old, replacement, want string }{
		{"method", `"documents.delete"`, `"documents.purge"`, "documents.purge"},
		{"namespace", `"auth.whoami"`, `"team.whoami"`, "team.whoami"},
		{"param", `"locale"`, `"colour"`, "colour"},
		{"code of a route", `"code": "ENVIRONMENT_PROTECTED"`, `"code": "NO_SUCH_CODE"`, "NO_SUCH_CODE"},
		{"code of the policy", `"VALIDATION_ERROR": 400`, `"NO_SUCH_CODE": 400`, "NO_SUCH_CODE"},
		{"local helper", `"documents.verifyFile"`, `"documents.verifyUrl"`, "documents.verifyUrl"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := build(t, tt.old, tt.replacement); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to name %s", err, tt.want)
			}
		})
	}
}

// A census param that is a plain Go argument nothing describes stops the extraction,
// as such an argument of a helper does.
func TestCensusRowNoDescription(t *testing.T) {
	m, err := build(t, "", "")
	if err != nil {
		t.Fatal(err)
	}
	args := []goArg{{name: "colour", typ: "string", base: "string"}}
	row, err := m.censusRow(contractParam{Name: "colour"}, args, surfaceMap{})
	if err == nil || !strings.Contains(err.Error(), "param colour: no description") {
		t.Errorf("censusRow = %+v, %v, want no description", row, err)
	}
}

func TestErrorsPage(t *testing.T) {
	m, err := build(t, "", "")
	if err != nil {
		t.Fatal(err)
	}
	page := renderErrorsPage(m)
	// Each heading is followed by the codes of its table, and of no later one.
	rest := page
	for _, want := range []string{
		"## SDK-internal", `"network_error"`, `"timeout"`,
		"## 400 Bad Request", `"VALIDATION_ERROR"`,
		"## 401 Unauthorized", `"INVALID_API_KEY"`,
		"## 403 Forbidden", `"ENVIRONMENT_PROTECTED"`, `"PROJECT_ACCESS_REQUIRES_PRO"`,
	} {
		_, after, found := strings.Cut(rest, want)
		if !found {
			t.Fatalf("errors page: %s is missing or out of order:\n%s", want, page)
		}
		rest = after
	}
}

// The options are constructors, which go/doc files under the type they return.
func TestTypesPageOptions(t *testing.T) {
	m, err := build(t, "", "")
	if err != nil {
		t.Fatal(err)
	}
	page := renderTypesPage(m)
	for _, want := range []string{
		"\n- `option.WithAPIKey` — WithAPIKey sets",
		"\n- `option.WithDownloadTimeout` — ",
		// A first sentence wrapped over several source lines stays one list item.
		"\n- `option.WithRequestTimeout` — WithRequestTimeout overrides the per-request deadline for a single call.\n- ",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("types page: no %q in:\n%s", want, page)
		}
	}
}

func TestCodeTexts(t *testing.T) {
	tests := []struct{ name, source, want, wantErr string }{
		{"the name and its verb are cut", "// ErrCodeA marks a [Client] that\n// failed.\nErrCodeA = \"a\"", "A Client that failed.", ""},
		{"is", "// ErrCodeA is gone.\nErrCodeA = \"a\"", "Gone.", ""},
		{"the status is cut too", "// ErrCodeA is a 404: no id matches.\nErrCodeA = \"a\"", "No id matches.", ""},
		{"another opening is kept", "// Seen on {x}.\nErrCodeA = \"a\"", "Seen on {x}.", ""},
		{"the first constant of a value wins", "// ErrCodeA marks one.\nErrCodeA = \"a\"\n// ErrCodeB marks two.\nErrCodeB = \"a\"", "One.", ""},
		{"no comment", "ErrCodeA = \"a\"", "", "ErrCodeA"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "codes.go")
			if err := os.WriteFile(path, []byte("package p\nconst (\n"+tt.source+"\n)\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := codeTexts([]string{path})
			switch {
			case tt.wantErr != "":
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("error = %v, want it to name %s", err, tt.wantErr)
				}
			case err != nil || got["a"] != tt.want:
				t.Errorf("text = %q, %v, want %q", got["a"], err, tt.want)
			}
		})
	}
}

// The description is written as `description: "<out>"` in YAML frontmatter.
// For the escapes escapeFrontmatter produces (\\ and \"), a YAML double-quoted
// scalar and a Go interpreted string literal read the same, so strconv.Unquote
// stands in for the YAML parse.
func TestEscapeFrontmatter(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string // what the frontmatter value reads back as
	}{
		{"colon and space (Documents.Proof)", "Proof returns the proof: a sha256.", "Proof returns the proof: a sha256."},
		{"double quote", `say "hi" now`, `say "hi" now`},
		{"backslash", `a\b`, `a\b`},
		{"backslash before quote", `a\"b`, `a\"b`},
		{"newline becomes a space", "one\ntwo", "one two"},
		{"cut at 150 runes", strings.Repeat("a", 200), strings.Repeat("a", 150)},
		{"multibyte rune across the 150 boundary", strings.Repeat("a", 149) + "éé", strings.Repeat("a", 149) + "é"},
		{"quote right at the cut is kept whole", strings.Repeat("a", 149) + `"b`, strings.Repeat("a", 149) + `"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := escapeFrontmatter(tt.in)
			got, err := strconv.Unquote(`"` + out + `"`)
			if err != nil {
				t.Fatalf("description: %q is not a valid quoted scalar: %v", out, err)
			}
			if got != tt.want {
				t.Errorf("read back %q, want %q", got, tt.want)
			}
		})
	}
}
