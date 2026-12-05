package polipage_test

// Document integrity (sdk-specification.md §7.7, §7.8): the cases the API
// contract cannot express.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	polipage "github.com/poli-page/sdk-go"
)

const (
	sha256OfABC   = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	sha256OfEmpty = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

// verifyServer answers POST /v1/integrity/verify with one match, counts the
// requests and records their bodies.
func verifyServer(t *testing.T) (server *httptest.Server, calls *atomic.Int32, bodies func() []string) {
	t.Helper()
	calls = new(atomic.Int32)
	var mu sync.Mutex
	var seen []string
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, string(body))
		mu.Unlock()
		if r.Method != http.MethodPost || r.URL.Path != "/v1/integrity/verify" {
			t.Errorf("request = %s %s, want POST /v1/integrity/verify", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"matches":[{"documentId":"doc_1","projectSlug":"billing","templateSlug":null,"environment":"sandbox","createdAt":"2026-12-01T10:00:00Z","state":"available","extra":1}]}`)
	}))
	t.Cleanup(server.Close)
	return server, calls, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}

func wantBody(t *testing.T, got []string, hash string) {
	t.Helper()
	if want := `{"sha256":"` + hash + `"}`; len(got) != 1 || got[0] != want {
		t.Errorf("request bodies = %q, want [%s]", got, want)
	}
}

func TestDocuments_VerifyBytes_sendsTheHashOfTheBytes(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"abc":   {[]byte("abc"), sha256OfABC},
		"empty": {[]byte{}, sha256OfEmpty},
		"nil":   {nil, sha256OfEmpty},
		// Only the bytes of the slice are hashed, not the array behind it.
		"subslice": {[]byte("xxabcyy")[2:5], sha256OfABC},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server, _, bodies := verifyServer(t)
			client := newTestClient(t, server)
			res, err := client.Documents.VerifyBytes(context.Background(), tc.data)
			if err != nil {
				t.Fatalf("VerifyBytes err = %v", err)
			}
			wantBody(t, bodies(), tc.want)
			if len(res.Matches) != 1 || res.Matches[0].DocumentID != "doc_1" || res.Matches[0].TemplateSlug != nil {
				t.Errorf("Matches = %+v, want the mock's match", res.Matches)
			}
		})
	}
}

func TestDocuments_VerifyFile_sendsTheHashOfTheFile(t *testing.T) {
	t.Parallel()
	server, _, bodies := verifyServer(t)
	client := newTestClient(t, server)
	path := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := client.Documents.VerifyFile(context.Background(), path)
	if err != nil {
		t.Fatalf("VerifyFile err = %v", err)
	}
	wantBody(t, bodies(), sha256OfABC)
	if len(res.Matches) != 1 || res.Matches[0].State != "available" {
		t.Errorf("Matches = %+v, want the mock's match", res.Matches)
	}
}

func TestDocuments_VerifyFile_followsASymlinkToARegularFile(t *testing.T) {
	t.Parallel()
	server, _, bodies := verifyServer(t)
	client := newTestClient(t, server)
	dir := t.TempDir()
	target := filepath.Join(dir, "real.pdf")
	link := filepath.Join(dir, "link.pdf")
	if err := os.WriteFile(target, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create a symlink here: %v", err)
	}
	if _, err := client.Documents.VerifyFile(context.Background(), link); err != nil {
		t.Fatalf("VerifyFile err = %v", err)
	}
	wantBody(t, bodies(), sha256OfABC)
}

func TestDocuments_Verify_noMatchIsAnEmptySliceNotNil(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{"empty list": `{"matches":[]}`, "null": `{"matches":null}`, "absent": `{}`} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, body)
			}))
			t.Cleanup(server.Close)
			client := newTestClient(t, server)
			res, err := client.Documents.Verify(context.Background(), strings.Repeat("0", 64))
			if err != nil {
				t.Fatalf("Verify err = %v", err)
			}
			if res.Matches == nil || len(res.Matches) != 0 {
				t.Errorf("Matches = %#v, want a non-nil empty slice", res.Matches)
			}
			if raw, _ := json.Marshal(res); string(raw) != `{"matches":[]}` {
				t.Errorf("JSON = %s, want {\"matches\":[]}", raw)
			}
		})
	}
}

func TestDocuments_Verify_sendsTheArgumentAsGiven(t *testing.T) {
	t.Parallel()
	server, _, bodies := verifyServer(t)
	client := newTestClient(t, server)
	if _, err := client.Documents.Verify(context.Background(), "ABC"); err != nil {
		t.Fatalf("Verify err = %v", err)
	}
	wantBody(t, bodies(), "ABC")
}

// wantReadIOError checks the io_error of a file helper: the message built
// like the write failure, no status, the cause wrapped, never retryable.
func wantReadIOError(t *testing.T, err error, path string) *polipage.Error {
	t.Helper()
	var pErr *polipage.Error
	if !errors.As(err, &pErr) || pErr.Code != polipage.ErrCodeIOError {
		t.Fatalf("err = %v (%T), want *Error with Code=io_error", err, err)
	}
	if !strings.HasPrefix(pErr.Message, "Failed to read file: "+path+": ") {
		t.Errorf("Message = %q, want the prefix %q", pErr.Message, "Failed to read file: "+path+": ")
	}
	if pErr.Cause == nil || pErr.StatusCode != 0 || pErr.IsRetryable() {
		t.Errorf("err = %+v, want a Cause, no status, not retryable", pErr)
	}
	return pErr
}

func TestDocuments_VerifyFile_missingFileIsIOErrorWithoutRequest(t *testing.T) {
	t.Parallel()
	server, calls, _ := verifyServer(t)
	client := newTestClient(t, server)
	path := filepath.Join(t.TempDir(), "missing.pdf")
	_, err := client.Documents.VerifyFile(context.Background(), path)
	pErr := wantReadIOError(t, err, path)
	// The reason is the OS's own text: exact on Unix, different on Windows.
	if runtime.GOOS != "windows" {
		if want := "Failed to read file: " + path + ": no such file or directory"; pErr.Message != want {
			t.Errorf("Message = %q, want %q", pErr.Message, want)
		}
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("errors.Is(err, fs.ErrNotExist) = false: the os error must be the Cause")
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("requests = %d, want 0", n)
	}
}

func TestDocuments_VerifyFile_cancelledContextIsAbortedWithoutRequest(t *testing.T) {
	t.Parallel()
	server, calls, _ := verifyServer(t)
	client := newTestClient(t, server)
	path := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := client.Documents.VerifyFile(ctx, path)
	var pErr *polipage.Error
	if !errors.As(err, &pErr) || pErr.Code != polipage.ErrCodeAborted {
		t.Fatalf("err = %v, want *Error with Code=aborted", err)
	}
	if !errors.Is(err, context.Canceled) || pErr.IsRetryable() {
		t.Errorf("err = %+v, want context.Canceled as the cause and not retryable", pErr)
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("requests = %d, want 0", n)
	}
}

func TestDocuments_VerifyFile_directoryIsIOErrorWithoutRequest(t *testing.T) {
	t.Parallel()
	server, calls, _ := verifyServer(t)
	client := newTestClient(t, server)
	dir := t.TempDir()
	_, err := client.Documents.VerifyFile(context.Background(), dir)
	pErr := wantReadIOError(t, err, dir)
	if want := "Failed to read file: " + dir + ": not a regular file"; pErr.Message != want {
		t.Errorf("Message = %q, want %q", pErr.Message, want)
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("requests = %d, want 0", n)
	}
}

func TestDocuments_Proof_happyPathAndForwardCompat(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var seenPath, seenMethod, seenIdem string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenPath, seenMethod, seenIdem = r.URL.EscapedPath(), r.Method, r.Header.Get("Idempotency-Key")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"proof":{"iss":"https://api.poli.page","iat":1764842400,"type":"poli-page.document-proof","version":2,
			"future":{"a":1},
			"document":{"id":"doc a/b","organizationId":"org_1","projectId":null,"projectSlug":null,"templateSlug":"invoice","environment":"staging","createdAt":"2026-12-01T10:00:00Z","pageCount":2,"sizeBytes":4096,"format":"A4","state":"archived","seal":"s"},
			"hashes":{"pdfSha256":"`+sha256OfABC+`","dataSha256":null,"bundleHash":"b"},"engineVersion":null},
			"jws":"a.b.c"}`)
	}))
	t.Cleanup(server.Close)
	client := newTestClient(t, server)
	res, err := client.Documents.Proof(context.Background(), "doc a/b")
	if err != nil {
		t.Fatalf("Proof err = %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if seenMethod != http.MethodGet || seenPath != "/v1/documents/doc%20a%2Fb/proof" || seenIdem != "" {
		t.Errorf("request = %s %s (Idempotency-Key %q), want GET /v1/documents/doc%%20a%%2Fb/proof without a key", seenMethod, seenPath, seenIdem)
	}
	p := res.Proof
	if res.JWS != "a.b.c" || p.Version != 2 || p.Document.State != "archived" || p.Document.Environment != "staging" {
		t.Errorf("res = %+v, want the open values unchanged", res)
	}
	if p.EngineVersion != nil || p.Document.ProjectID != nil || p.Hashes.DataSha256 != nil || p.Hashes.BundleHash == nil || *p.Hashes.BundleHash != "b" {
		t.Errorf("nullable fields = %+v", p)
	}
	if p.Hashes.PdfSha256 != sha256OfABC || p.Document.PageCount != 2 || p.IAT != 1764842400 {
		t.Errorf("proof = %+v", p)
	}
}

func TestDocuments_Proof_nonJSONAnswerIsInvalidResponse(t *testing.T) {
	t.Parallel()
	server, calls := htmlServer(t, http.StatusOK, "not json")
	client := newTestClient(t, server)
	_, err := client.Documents.Proof(context.Background(), "doc_1")
	wantInvalidResponse(t, err, http.StatusOK)
	if n := calls.Load(); n != 1 {
		t.Errorf("requests = %d, want 1: never retried", n)
	}
}

func TestDocuments_Verify_nonJSONAnswerIsInvalidResponse(t *testing.T) {
	t.Parallel()
	server, calls := htmlServer(t, http.StatusOK, "not json")
	client := newTestClient(t, server)
	_, err := client.Documents.Verify(context.Background(), sha256OfABC)
	wantInvalidResponse(t, err, http.StatusOK)
	if n := calls.Load(); n != 1 {
		t.Errorf("requests = %d, want 1: never retried", n)
	}
}

func TestDocumentDescriptor_sha256NullOrAbsentIsNil(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("a", 64)
	for name, tc := range map[string]struct {
		extra string
		want  *string
	}{
		"null":    {`"sha256":null,`, nil},
		"absent":  {``, nil},
		"present": {`"sha256":"` + hash + `",`, &hash},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var doc polipage.DocumentDescriptor
			raw := strings.Replace(canonicalDescriptorJSON(), `"sizeBytes":4096,`, `"sizeBytes":4096,`+tc.extra, 1)
			if err := json.Unmarshal([]byte(raw), &doc); err != nil {
				t.Fatal(err)
			}
			if (doc.SHA256 == nil) != (tc.want == nil) || (tc.want != nil && *doc.SHA256 != *tc.want) {
				t.Errorf("SHA256 = %v, want %v", doc.SHA256, tc.want)
			}
		})
	}
}
