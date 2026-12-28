// Command extract-api reads the public surface of the Poli Page Go SDK and emits
// the docs/src/content/docs/reference/ tree consumed by the Starlight site.
//
// The names of the methods, params and error codes come from the contract census
// (contract.json); signatures, types and doc comments come from the Go sources
// (go/parser + go/doc). A census name the sources do not have stops the run.
//
// Run from the repo root or from docs/. POLI_CONTRACT names contract.json; when
// it is unset, the one api-contract.pin names is downloaded.
//
// Output shape is defined by docs/src/preset/ (the §4 reference contract):
//
//	reference/
//	  client.mdx
//	  methods/<slug>.mdx       (one per census method, local helper and RenderToFile)
//	  types.mdx
//	  errors.mdx
//	  runtime-support.mdx
//	  _meta.json
//
// Each method page includes a verbatim copy of examples/<slug>/main.go —
// the example is what's tested by the SDK's CI, so the docs cannot drift
// from working code.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/poli-page/sdk-go/internal/contractpin"
)

const (
	moduleName       = "github.com/poli-page/sdk-go"
	extractorVersion = "0.2.0"
)

func main() {
	here, err := os.Getwd()
	must(err)

	// The extractor is invoked from docs/ via `npm run extract`. Climb to repo root.
	repoRoot := here
	if filepath.Base(here) == "docs" {
		repoRoot = filepath.Dir(here)
	}
	// When invoked as `go run ./scripts/extract-api/main.go`, here is repo root.
	// When invoked via `npm run extract` from docs/, here is docs/. Both work.

	refOut := filepath.Join(repoRoot, "docs", "src", "content", "docs", "reference")
	methodsOut := filepath.Join(refOut, "methods")

	// 1. Read the census and the sources.
	census, err := readContract(repoRoot)
	must(err)
	m, err := buildModel(repoRoot, census)
	must(err)

	// 2. Clear previous output and recreate.
	if err := os.RemoveAll(refOut); err != nil && !os.IsNotExist(err) {
		log.Fatalf("extract-api: cannot clear %s: %v", refOut, err)
	}
	must(os.MkdirAll(methodsOut, 0o755))

	// 3. Build each page.
	must(os.WriteFile(filepath.Join(refOut, "client.mdx"), []byte(renderClientPage(m)), 0o644))

	for _, target := range m.methods {
		examplePath := filepath.Join(repoRoot, "examples", target.example, "main.go")
		example, err := os.ReadFile(examplePath)
		if err != nil {
			log.Fatalf("extract-api: example file missing for %s: %s", target.slug, examplePath)
		}
		page := renderMethodPage(target, string(example))
		must(os.WriteFile(filepath.Join(methodsOut, target.slug+".mdx"), []byte(page), 0o644))
	}

	must(os.WriteFile(filepath.Join(refOut, "types.mdx"), []byte(renderTypesPage(m)), 0o644))
	must(os.WriteFile(filepath.Join(refOut, "errors.mdx"), []byte(renderErrorsPage(m)), 0o644))
	must(os.WriteFile(filepath.Join(refOut, "runtime-support.mdx"), []byte(renderRuntimeSupportPage()), 0o644))

	meta := buildMetaSidecar(m)
	metaBytes, err := json.MarshalIndent(meta, "", "  ")
	must(err)
	must(os.WriteFile(filepath.Join(refOut, "_meta.json"), append(metaBytes, '\n'), 0o644))

	fmt.Printf("extract-api: wrote %s\n", refOut)
}

func must(err error) {
	if err != nil {
		log.Fatalf("extract-api: %v", err)
	}
}

// ---------------------------------------------------------------------------
// The census: contract.json and surface.map
// ---------------------------------------------------------------------------

// contract is the part of contract.json the reference is built from.
type contract struct {
	SDKMethods []struct {
		Method string          `json:"method"`
		Route  string          `json:"route"`
		Params []contractParam `json:"params"`
	} `json:"sdkMethods"`
	// LocalHelpers are the methods that hash on the caller's side.
	LocalHelpers []string `json:"localHelpers"`
	Errors       []struct {
		Method string `json:"method"`
		Route  string `json:"route"`
		Code   string `json:"code"`
	} `json:"errors"`
	Routes []struct {
		Method    string `json:"method"`
		Path      string `json:"path"`
		Responses []struct {
			Status int `json:"status"`
			Body   struct {
				Kind string `json:"kind"`
			} `json:"body"`
		} `json:"responses"`
	} `json:"routes"`
	Policy struct {
		APICodes  map[string]int      `json:"apiCodes"`
		SDKErrors map[string]struct{} `json:"sdkErrors"`
	} `json:"policy"`
	ReservedCodes map[string]int `json:"reservedCodes"`
}

type contractParam struct {
	Name     string `json:"name"`
	Required bool   `json:"required"`
}

// surfaceMap is the part of surface.map that ties census names to Go names.
type surfaceMap struct {
	Types  map[string][]string `json:"types"`
	Codes  []string            `json:"codes"`
	Params map[string]string   `json:"params"`
}

// readContract reads the file POLI_CONTRACT names, or else downloads the
// contract.json of the commit api-contract.pin names.
func readContract(repoRoot string) (*contract, error) {
	var data []byte
	var err error
	if path := os.Getenv("POLI_CONTRACT"); path != "" {
		data, err = os.ReadFile(path)
	} else {
		data, err = downloadContract(repoRoot)
	}
	if err != nil {
		return nil, err
	}
	var c contract
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("contract.json: %w", err)
	}
	return &c, nil
}

func downloadContract(repoRoot string) ([]byte, error) {
	commit, err := contractpin.Commit(repoRoot)
	if err != nil {
		return nil, err
	}
	url := fmt.Sprintf("https://raw.githubusercontent.com/poli-page/api-contract/%s/contract.json", commit)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return contractpin.Fetch(ctx, url, time.Second)
}

// ---------------------------------------------------------------------------
// The model: the census names resolved against the Go sources
// ---------------------------------------------------------------------------

type model struct {
	pkg, optionPkg *doc.Package
	methods        []method
	sdkErrors      []errorRow         // the codes the SDK sets itself
	apiErrors      map[int][]errorRow // the API codes, by HTTP status
}

type method struct {
	name      string // "Render.PDF", "RenderToFile"
	namespace string // the Client field, "" for a top-level function
	slug      string // file slug under reference/methods/
	example   string // examples/<dir>/main.go
	fn        *doc.Func
	params    []paramRow
	errors    []errorRow
}

type paramRow struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

type errorRow struct {
	Code string `json:"code"`
	When string `json:"when"`
}

// helperCalls gives the census method each helper calls. A helper is not a
// route of its own: it fails the ways that method does.
var helperCalls = map[string]string{
	"documents.verifyBytes": "documents.verify",
	"documents.verifyFile":  "documents.verify",
	"renderToFile":          "render.pdfStream",
}

// fileHelper is the one public function the census does not list.
const fileHelper = "renderToFile"

func buildModel(repoRoot string, c *contract) (*model, error) {
	raw, err := os.ReadFile(filepath.Join(repoRoot, "surface.map"))
	if err != nil {
		return nil, err
	}
	var surface surfaceMap
	if err := json.Unmarshal(raw, &surface); err != nil {
		return nil, fmt.Errorf("surface.map: %w", err)
	}
	var codeFiles []string
	for _, file := range surface.Codes {
		codeFiles = append(codeFiles, filepath.Join(repoRoot, file))
	}
	texts, err := codeTexts(codeFiles)
	if err != nil {
		return nil, err
	}

	m := &model{
		pkg:       parsePkg(repoRoot, "polipage"),
		optionPkg: parsePkg(filepath.Join(repoRoot, "option"), "option"),
		apiErrors: map[int][]errorRow{},
	}

	routes := map[string]string{} // census method -> route
	params := map[string][]contractParam{}
	var names []string
	for _, sm := range c.SDKMethods {
		names = append(names, sm.Method)
		routes[sm.Method] = sm.Route
		params[sm.Method] = sm.Params
	}
	for _, name := range append(slices.Clone(c.LocalHelpers), fileHelper) {
		route, ok := routes[helperCalls[name]]
		if !ok {
			return nil, fmt.Errorf("%s: no census method in helperCalls for this helper", name)
		}
		names = append(names, name)
		routes[name] = route
	}

	for _, name := range names {
		target, err := m.resolve(name, surface)
		if err != nil {
			return nil, err
		}
		target.slug = slug(name)
		target.example = target.slug
		if _, err := os.Stat(filepath.Join(repoRoot, "examples", target.slug, "main.go")); err != nil && helperCalls[name] != "" {
			target.example = slug(helperCalls[name])
		}
		target.params, err = m.paramRows(target.fn, params[name], surface)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		target.errors, err = errorRows(c, routes[name], target.fn, texts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		m.methods = append(m.methods, target)
	}

	for _, code := range slices.Sorted(maps.Keys(c.Policy.SDKErrors)) {
		if _, ok := c.Policy.APICodes[code]; ok {
			continue // raised by the SDK too, but listed with the API codes
		}
		row, err := textRow(code, texts)
		if err != nil {
			return nil, err
		}
		m.sdkErrors = append(m.sdkErrors, row)
	}
	statuses := maps.Clone(c.Policy.APICodes)
	maps.Copy(statuses, c.ReservedCodes)
	for _, code := range slices.Sorted(maps.Keys(statuses)) {
		row, err := textRow(code, texts)
		if err != nil {
			return nil, err
		}
		m.apiErrors[statuses[code]] = append(m.apiErrors[statuses[code]], row)
	}
	return m, nil
}

// resolve finds the Go function or method of a census name. The two spellings
// differ only in case ("pdfStream" and "PDFStream").
func (m *model) resolve(name string, surface surfaceMap) (method, error) {
	namespace, short, found := strings.Cut(name, ".")
	if !found {
		for _, f := range m.pkg.Funcs {
			if strings.EqualFold(f.Name, name) {
				return method{name: f.Name, fn: f}, nil
			}
		}
		return method{}, fmt.Errorf("%s: no such function", name)
	}
	for _, typeName := range surface.Types[namespace] {
		t := findType(m.pkg, typeName)
		if t == nil {
			continue
		}
		for _, f := range t.Methods {
			if strings.EqualFold(f.Name, short) {
				return method{name: typeName + "." + f.Name, namespace: typeName, fn: f}, nil
			}
		}
	}
	return method{}, fmt.Errorf("%s: no such method on the types surface.map names", name)
}

var camelBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// slug is the file name of a census method: "render.pdfStream" is
// "render-pdf-stream", as the contract's docs check expects it.
func slug(name string) string {
	name = camelBoundary.ReplaceAllString(name, "$1-$2")
	return strings.ToLower(strings.ReplaceAll(name, ".", "-"))
}

// argTexts describes the arguments that no doc comment does. The others are
// described by the doc comment of their type or struct field.
var argTexts = map[string]string{
	"ctx":    "Cancels the call, or bounds it with a deadline.",
	"c":      "The client that renders the PDF.",
	"id":     "The document's id (DocumentDescriptor.DocumentID).",
	"sha256": "The SHA-256 of the PDF, 64 lowercase hex characters.",
	"data":   "The bytes of the PDF.",
	"path":   "The path of the file.",
}

type goArg struct {
	name, typ, base string // base is typ without "...", "*" and the package
	variadic        bool
}

func goArgs(fn *doc.Func) []goArg {
	var args []goArg
	for _, f := range fn.Decl.Type.Params.List {
		typ := formatExpr(f.Type)
		base := strings.TrimLeft(typ, ".*")
		base = base[strings.LastIndex(base, ".")+1:]
		_, variadic := f.Type.(*ast.Ellipsis)
		for _, n := range f.Names {
			args = append(args, goArg{n.Name, typ, base, variadic})
		}
	}
	return args
}

// paramRows is the parameter table of fn. For a census method it holds ctx,
// the params the census lists under their Go spelling, then the options; a
// helper, which the census does not describe, lists its Go arguments.
func (m *model) paramRows(fn *doc.Func, census []contractParam, surface surfaceMap) ([]paramRow, error) {
	args := goArgs(fn)
	var rows []paramRow
	add := func(a goArg) error {
		text, err := m.argText(a)
		if err != nil {
			return err
		}
		rows = append(rows, paramRow{Name: a.name, Type: a.typ, Required: !a.variadic, Description: text})
		return nil
	}
	if census == nil {
		for _, a := range args {
			if err := add(a); err != nil {
				return nil, err
			}
		}
		return rows, nil
	}

	for _, a := range args {
		if a.base == "Context" {
			if err := add(a); err != nil {
				return nil, err
			}
		}
	}
	for _, p := range census {
		row, err := m.censusRow(p, args, surface)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	for _, a := range args {
		if a.variadic {
			if err := add(a); err != nil {
				return nil, err
			}
		}
	}
	return rows, nil
}

// argText is the description of a Go argument.
func (m *model) argText(a goArg) (string, error) {
	text := argTexts[a.name]
	if text == "" {
		text = m.typeText(a.base)
	}
	if text == "" {
		return "", fmt.Errorf("param %s: no description", a.name)
	}
	return text, nil
}

// censusRow finds a census param among the Go arguments: by name, by the type
// surface.map gives that param, or as a struct field with that JSON name.
func (m *model) censusRow(p contractParam, args []goArg, surface surfaceMap) (paramRow, error) {
	for _, a := range args {
		if strings.EqualFold(a.name, p.Name) || surface.Params[a.base] == p.Name {
			text, err := m.argText(a)
			if err != nil {
				return paramRow{}, err
			}
			return paramRow{Name: a.name, Type: a.typ, Required: p.Required, Description: text}, nil
		}
		t := findType(m.pkg, a.base)
		if t == nil {
			continue
		}
		spec, ok := t.Decl.Specs[0].(*ast.TypeSpec)
		if !ok {
			continue
		}
		st, ok := spec.Type.(*ast.StructType)
		if !ok {
			continue
		}
		for _, f := range st.Fields.List {
			if f.Tag == nil || len(f.Names) == 0 {
				continue
			}
			tag, err := strconv.Unquote(f.Tag.Value)
			if err != nil {
				return paramRow{}, err
			}
			if jsonName, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ","); jsonName != p.Name {
				continue
			}
			text := plainText(f.Doc.Text(), f.Names[0].Name)
			if text == "" {
				return paramRow{}, fmt.Errorf("param %s: %s.%s has no doc comment", p.Name, a.base, f.Names[0].Name)
			}
			return paramRow{Name: a.name + "." + f.Names[0].Name, Type: formatExpr(f.Type), Required: p.Required, Description: text}, nil
		}
	}
	return paramRow{}, fmt.Errorf("param %s of the census is not a Go argument", p.Name)
}

// typeText is the first sentence of the doc comment of an SDK type.
func (m *model) typeText(name string) string {
	for _, pkg := range []*doc.Package{m.pkg, m.optionPkg} {
		if t := findType(pkg, name); t != nil {
			return firstSentence(plainText(t.Doc, name))
		}
	}
	return ""
}

// errorRows lists what a method can fail with: the codes the census gives its
// route, and those the SDK raises itself around the request.
func errorRows(c *contract, route string, fn *doc.Func, texts map[string]string) ([]errorRow, error) {
	var codes []string
	for _, e := range c.Errors {
		if e.Method+" "+e.Route == route {
			codes = append(codes, e.Code)
		}
	}
	slices.SortFunc(codes, func(a, b string) int {
		if byStatus := c.Policy.APICodes[a] - c.Policy.APICodes[b]; byStatus != 0 {
			return byStatus
		}
		return strings.Compare(a, b)
	})
	codes = slices.Compact(codes)
	raised := []string{"INTERNAL_ERROR", "invalid_options", "network_error", "timeout", "aborted"}
	// The render calls refuse an input without a project before the request.
	if slices.ContainsFunc(goArgs(fn), func(a goArg) bool { return a.base == "RenderInput" }) {
		raised = append(raised, "PROJECT_REQUIRED_FOR_DOCUMENT")
	}
	for _, code := range raised {
		if !slices.Contains(codes, code) {
			codes = append(codes, code)
		}
	}

	kind, err := answerKind(c, route)
	if err != nil {
		return nil, err
	}
	if kind == "json" {
		codes = append(codes, "invalid_response")
	}
	// The methods that answer with the PDF itself download it.
	downloads := fn.Name == "RenderToFile"
	for _, r := range fn.Decl.Type.Results.List {
		if typ := formatExpr(r.Type); typ == "[]byte" || typ == "io.ReadCloser" {
			downloads = true
		}
	}
	if downloads {
		codes = append(codes, "DOWNLOAD_FAILED")
	}
	if strings.HasSuffix(fn.Name, "File") {
		codes = append(codes, "io_error")
	}

	rows := make([]errorRow, 0, len(codes))
	for _, code := range codes {
		row, err := textRow(code, texts)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// answerKind is the body kind of the success answer of a route.
func answerKind(c *contract, route string) (string, error) {
	for _, r := range c.Routes {
		if r.Method+" "+r.Path != route {
			continue
		}
		for _, response := range r.Responses {
			if response.Status < http.StatusMultipleChoices {
				return response.Body.Kind, nil
			}
		}
	}
	return "", fmt.Errorf("route %s: the census has no success answer", route)
}

func textRow(code string, texts map[string]string) (errorRow, error) {
	text, ok := texts[code]
	if !ok {
		return errorRow{}, fmt.Errorf("code %s of the census has no Go constant", code)
	}
	return errorRow{Code: code, When: text}, nil
}

// codeTexts reads the error-code constants of files: value -> doc comment. Of
// two constants with one value, the first one speaks for it.
func codeTexts(files []string) (map[string]string, error) {
	texts := map[string]string{}
	fset := token.NewFileSet()
	for _, path := range files {
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok || len(value.Names) != 1 || len(value.Values) != 1 {
					continue
				}
				lit, ok := value.Values[0].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				code, err := strconv.Unquote(lit.Value)
				if err != nil {
					return nil, err
				}
				if _, seen := texts[code]; seen {
					continue
				}
				text := plainText(value.Doc.Text(), value.Names[0].Name)
				if text == "" {
					return nil, fmt.Errorf("%s: %s has no doc comment", path, value.Names[0].Name)
				}
				texts[code] = text
			}
		}
	}
	return texts, nil
}

// ---------------------------------------------------------------------------
// Package loading via go/parser + go/doc
// ---------------------------------------------------------------------------

// parsePkg returns the go/doc view of a package of the SDK, tests left out.
func parsePkg(dir, name string) *doc.Package {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Fatalf("extract-api: read dir %s: %v", dir, err)
	}
	var files []*ast.File
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		path := filepath.Join(dir, n)
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			log.Fatalf("extract-api: parse %s: %v", path, err)
		}
		if f.Name.Name != name {
			continue
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		log.Fatalf("extract-api: package %s not found in %s", name, dir)
	}
	docPkg, err := doc.NewFromFiles(fset, files, "./", doc.AllDecls)
	if err != nil {
		log.Fatalf("extract-api: doc.NewFromFiles %s: %v", dir, err)
	}
	return docPkg
}

// ---------------------------------------------------------------------------
// Helpers shared by every page renderer
// ---------------------------------------------------------------------------

func firstSentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if i := strings.Index(s, ". "); i >= 0 {
		return strings.TrimSpace(s[:i+1])
	}
	if i := strings.Index(s, ".\n"); i >= 0 {
		return strings.TrimSpace(s[:i+1])
	}
	return s
}

// cleanDoc returns the doc string ready for inclusion in an MDX lede:
//
//   - Whitespace is trimmed.
//   - Godoc-style identifier links like `[Render.PDF]` are unwrapped to
//     `Render.PDF`. MDX would otherwise parse them as Markdown links and
//     emit broken hrefs.
//   - Curly braces `{` `}` (e.g. in `*Error{Code: ErrCodeFoo}`) are
//     backslash-escaped — bare braces start an MDX expression and crash
//     the build.
//   - Bare angle brackets that look like JSX tags are escaped.
func cleanDoc(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = unwrapLinks(s)
	s = strings.ReplaceAll(s, "{", "\\{")
	s = strings.ReplaceAll(s, "}", "\\}")
	s = lessThanIdentRe.ReplaceAllString(s, "&lt;$1")
	return s
}

var (
	godocLinkRe     = regexp.MustCompile(`\[[A-Za-z_*][A-Za-z0-9_.*]*\]`)
	lessThanIdentRe = regexp.MustCompile(`<([A-Za-z/*])`)
)

// plainText is a doc comment as one line of plain text, for a table cell: godoc
// links are unwrapped and the opening "Name is " or "Name marks " is cut, with
// the HTTP status that may follow it ("a 401: ").
func plainText(comment, name string) string {
	s := unwrapLinks(strings.Join(strings.Fields(comment), " "))
	opening := regexp.MustCompile(`^` + regexp.QuoteMeta(name) + ` (marks|is) (a \d{3}: )?`)
	if rest := opening.ReplaceAllString(s, ""); rest != s && rest != "" {
		return strings.ToUpper(rest[:1]) + rest[1:]
	}
	return s
}

func unwrapLinks(s string) string {
	return godocLinkRe.ReplaceAllStringFunc(s, func(match string) string {
		return strings.TrimSuffix(strings.TrimPrefix(match, "["), "]")
	})
}

func escapeFrontmatter(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if r := []rune(s); len(r) > 150 {
		s = string(r[:150])
	}
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	return s
}

func findType(pkg *doc.Package, name string) *doc.Type {
	for _, t := range pkg.Types {
		if t.Name == name {
			return t
		}
	}
	return nil
}

// renderFuncSignature returns the canonical Go signature for a function or
// method, e.g.:
//
//	func (r *Render) PDF(ctx context.Context, in RenderInput, opts ...option.RequestOption) ([]byte, error)
func renderFuncSignature(fn *doc.Func) string {
	if fn == nil || fn.Decl == nil {
		return ""
	}
	// We have the *ast.FuncDecl; format manually to control spacing.
	d := fn.Decl
	var sb strings.Builder
	sb.WriteString("func ")
	if d.Recv != nil && len(d.Recv.List) > 0 {
		sb.WriteString("(")
		sb.WriteString(formatField(d.Recv.List[0]))
		sb.WriteString(") ")
	}
	sb.WriteString(d.Name.Name)
	sb.WriteString("(")
	if d.Type.Params != nil {
		sb.WriteString(formatFieldList(d.Type.Params))
	}
	sb.WriteString(")")
	if d.Type.Results != nil {
		sb.WriteString(" ")
		results := formatFieldList(d.Type.Results)
		if len(d.Type.Results.List) == 1 && len(d.Type.Results.List[0].Names) == 0 {
			sb.WriteString(results)
		} else {
			sb.WriteString("(")
			sb.WriteString(results)
			sb.WriteString(")")
		}
	}
	return sb.String()
}

func formatFieldList(fl *ast.FieldList) string {
	parts := make([]string, 0, len(fl.List))
	for _, f := range fl.List {
		parts = append(parts, formatField(f))
	}
	return strings.Join(parts, ", ")
}

func formatField(f *ast.Field) string {
	typeStr := formatExpr(f.Type)
	if len(f.Names) == 0 {
		return typeStr
	}
	names := make([]string, 0, len(f.Names))
	for _, n := range f.Names {
		names = append(names, n.Name)
	}
	return strings.Join(names, ", ") + " " + typeStr
}

func formatExpr(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return "*" + formatExpr(t.X)
	case *ast.SelectorExpr:
		return formatExpr(t.X) + "." + t.Sel.Name
	case *ast.ArrayType:
		return "[]" + formatExpr(t.Elt)
	case *ast.MapType:
		return "map[" + formatExpr(t.Key) + "]" + formatExpr(t.Value)
	case *ast.Ellipsis:
		return "..." + formatExpr(t.Elt)
	case *ast.InterfaceType:
		return "interface{}"
	case *ast.FuncType:
		var sb strings.Builder
		sb.WriteString("func(")
		if t.Params != nil {
			sb.WriteString(formatFieldList(t.Params))
		}
		sb.WriteString(")")
		if t.Results != nil && len(t.Results.List) > 0 {
			sb.WriteString(" ")
			if len(t.Results.List) == 1 && len(t.Results.List[0].Names) == 0 {
				sb.WriteString(formatExpr(t.Results.List[0].Type))
			} else {
				sb.WriteString("(")
				sb.WriteString(formatFieldList(t.Results))
				sb.WriteString(")")
			}
		}
		return sb.String()
	case *ast.IndexExpr:
		return formatExpr(t.X) + "[" + formatExpr(t.Index) + "]"
	case *ast.ChanType:
		return "chan " + formatExpr(t.Value)
	default:
		return fmt.Sprintf("%T", e)
	}
}

// ---------------------------------------------------------------------------
// Page renderers
// ---------------------------------------------------------------------------

func renderClientPage(m *model) string {
	var lede, sig string
	if t := findType(m.pkg, "Client"); t != nil {
		lede = cleanDoc(t.Doc)
		for _, f := range t.Funcs { // go/doc files a constructor under its type
			if f.Name == "NewClient" {
				sig = renderFuncSignature(f)
			}
		}
	}

	var namespaces []string
	links := map[string][]string{}
	var functions strings.Builder
	for _, target := range m.methods {
		if target.namespace == "" {
			functions.WriteString("- [`" + target.name + "`](./methods/" + target.slug + "/): " + firstSentence(cleanDoc(target.fn.Doc)) + "\n")
			continue
		}
		if !slices.Contains(namespaces, target.namespace) {
			namespaces = append(namespaces, target.namespace)
		}
		links[target.namespace] = append(links[target.namespace], "[`"+target.fn.Name+"`](./methods/"+target.slug+"/)")
	}
	var list strings.Builder
	for _, namespace := range namespaces {
		list.WriteString("- `client." + namespace + "`: " + strings.Join(links[namespace], ", ") + "\n")
	}

	return `---
title: Client
description: The polipage.Client type — the only entry point to the Go SDK.
---

import MethodSignature from '@preset/components/MethodSignature.astro';

<MethodSignature lang="go" code={` + "`" + sig + "`" + `} />

` + lede + `

## Constructor

` + "`NewClient`" + ` accepts a variadic list of ` + "`option.RequestOption`" + ` values. The only required option is ` + "`option.WithAPIKey`" + `; everything else has a sensible default. See [Types](../types/) for the full ` + "`option`" + ` surface.

## Namespaces

` + list.String() + `
## Functions

` + functions.String() + `
## See also
- [Types](../types/)
- [Errors](../errors/)
- [Runtime support](../runtime-support/)
`
}

func renderMethodPage(m method, example string) string {
	lede := cleanDoc(m.fn.Doc)
	if lede == "" {
		lede = m.name + " method."
	}

	return `---
title: ` + m.name + `
description: "` + escapeFrontmatter(firstSentence(lede)) + `"
sidebar:
  label: ` + m.name + `
---

import MethodSignature from '@preset/components/MethodSignature.astro';
import ParamsTable from '@preset/components/ParamsTable.astro';
import ErrorTable from '@preset/components/ErrorTable.astro';

<MethodSignature lang="go" code={` + "`" + renderFuncSignature(m.fn) + "`" + `} />

` + lede + `

## Parameters

<ParamsTable params={` + jsonText(m.params) + `} />
` + renderReturnsBlock(m.fn) + `
## Errors

<ErrorTable errors={` + jsonText(m.errors) + `} />

## Example

` + "```go\n" + strings.TrimRight(example, "\n") + "\n```" + `

## See also
- [Errors](../../errors/)
- [Configuration](../../../concepts/configuration/)
`
}

// jsonText is rows as the JavaScript literal of a component's prop.
func jsonText(rows any) string {
	b, err := json.Marshal(rows)
	must(err)
	return string(b)
}

func renderReturnsBlock(fn *doc.Func) string {
	if fn == nil || fn.Decl == nil || fn.Decl.Type.Results == nil {
		return ""
	}
	parts := []string{}
	for _, f := range fn.Decl.Type.Results.List {
		parts = append(parts, formatExpr(f.Type))
	}
	if len(parts) == 0 {
		return ""
	}
	return "\n## Returns\n\n`" + strings.Join(parts, ", ") + "`\n"
}

// ---------------------------------------------------------------------------
// Types page
// ---------------------------------------------------------------------------

func renderTypesPage(m *model) string {
	var sb strings.Builder
	sb.WriteString(`---
title: Types
description: Public types exported from github.com/poli-page/sdk-go and its option subpackage.
---

The Go SDK exposes the types below. Import any of them from the top-level ` + "`polipage`" + ` package (or the ` + "`option`" + ` subpackage for the functional options).

`)
	sb.WriteString("```go\n")
	sb.WriteString("import (\n")
	sb.WriteString("    polipage \"github.com/poli-page/sdk-go\"\n")
	sb.WriteString("    \"github.com/poli-page/sdk-go/option\"\n")
	sb.WriteString(")\n")
	sb.WriteString("```\n\n")

	for _, t := range m.pkg.Types {
		if !ast.IsExported(t.Name) {
			continue
		}
		sb.WriteString("### `" + t.Name + "`\n\n")
		doc := cleanDoc(t.Doc)
		if doc == "" {
			doc = "_(See the source for the full definition.)_"
		}
		sb.WriteString(doc + "\n\n")
	}

	// Functional options from the option package.
	sb.WriteString("## Functional options\n\n")
	sb.WriteString("Options live in the `option` subpackage, listed here by the type they produce.\n")
	for _, t := range m.optionPkg.Types {
		if len(t.Funcs) == 0 { // go/doc files a constructor under the type it returns
			continue
		}
		sb.WriteString("\n### `option." + t.Name + "`\n\n")
		for _, f := range t.Funcs {
			if ast.IsExported(f.Name) {
				oneLine := strings.Join(strings.Fields(f.Doc), " ")
				sb.WriteString("- `option." + f.Name + "` — " + firstSentence(cleanDoc(oneLine)) + "\n")
			}
		}
	}
	sb.WriteString("\nSee [the source on GitHub](https://github.com/poli-page/sdk-go/blob/main/types.go) for the full struct definitions.\n")
	return sb.String()
}

// ---------------------------------------------------------------------------
// Errors page
// ---------------------------------------------------------------------------

func renderErrorsPage(m *model) string {
	var sb strings.Builder
	sb.WriteString(`---
title: Errors
description: All error codes returned by the SDK, grouped by source.
---

import ErrorTable from '@preset/components/ErrorTable.astro';

Every failure returned by the SDK is a ` + "`*polipage.Error`" + ` with a ` + "`Code`" + `. SDK-internal codes are lowercase; codes from the API are uppercase, listed below by HTTP status.

## SDK-internal

<ErrorTable errors={` + jsonText(m.sdkErrors) + `} />
`)
	for _, status := range slices.Sorted(maps.Keys(m.apiErrors)) {
		fmt.Fprintf(&sb, "\n## %d %s\n\n<ErrorTable errors={%s} />\n", status, http.StatusText(status), jsonText(m.apiErrors[status]))
	}
	return sb.String()
}

// ---------------------------------------------------------------------------
// Runtime support
// ---------------------------------------------------------------------------

func renderRuntimeSupportPage() string {
	return `---
title: Runtime support
description: Supported Go versions and operating systems for github.com/poli-page/sdk-go.
---

import RuntimeMatrix from '@preset/components/RuntimeMatrix.astro';

The Go SDK is built and tested against the matrix below.

<RuntimeMatrix matrix={{
  runtimes: ['1.25', '1.26'],
  os: ['linux', 'macos', 'windows'],
  cells: {
    '1.25': { linux: 'tested', macos: 'supported', windows: 'supported' },
    '1.26': { linux: 'tested', macos: 'tested',    windows: 'tested' },
  },
}} />

The minimum supported Go version is **1.25**. The SDK tracks Go's own support window (the latest two minors); older versions may work but are not tested.

## Dependencies

The SDK has no third-party dependencies. It uses only the Go standard library — ` + "`net/http`" + `, ` + "`encoding/json`" + `, ` + "`log/slog`" + `, ` + "`context`" + `, and ` + "`crypto/rand`" + ` for the UUID v4 idempotency key.
`
}

// ---------------------------------------------------------------------------
// _meta.json
// ---------------------------------------------------------------------------

func buildMetaSidecar(m *model) any {
	type entry struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	}
	methods := make([]entry, 0, len(m.methods))
	for _, target := range m.methods {
		methods = append(methods, entry{Slug: target.slug, Name: target.name})
	}
	type errCode struct {
		Code string `json:"code"`
	}
	rows := slices.Clone(m.sdkErrors)
	for _, status := range slices.Sorted(maps.Keys(m.apiErrors)) {
		rows = append(rows, m.apiErrors[status]...)
	}
	errs := make([]errCode, 0, len(rows))
	for _, row := range rows {
		errs = append(errs, errCode{Code: row.Code})
	}
	return map[string]any{
		"language": "go",
		"package": map[string]any{
			"kind": "go-module",
			"path": moduleName,
		},
		"extractedAt":      time.Now().UTC().Format(time.RFC3339),
		"extractorVersion": extractorVersion,
		"client":           map[string]any{"name": "Client", "kind": "struct"},
		"methods":          methods,
		"errors":           errs,
	}
}
