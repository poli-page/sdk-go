package polipage_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

// minimalInput is the smallest valid render input for transport-level tests.
func minimalInput() polipage.RenderInput {
	return polipage.RenderInput{Project: "x", Template: "y", Data: map[string]any{}}
}

func newTestClient(t *testing.T, server *httptest.Server, extra ...option.RequestOption) *polipage.Client {
	t.Helper()
	opts := append([]option.RequestOption{
		option.WithAPIKey("pp_sandbox_xyz"),
		option.WithBaseURL(server.URL),
		option.WithHTTPClient(server.Client()),
		option.WithRetryDelay(1 * time.Millisecond), // keep retry tests fast
	}, extra...)
	return polipage.NewClient(opts...)
}

func TestRender_Document_sendsPOSTToRenderWithHeaders(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/v1/render" {
			t.Errorf("path = %s, want /v1/render", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer pp_sandbox_xyz" {
			t.Errorf("Authorization = %q, want Bearer pp_sandbox_xyz", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q, want application/json", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	client := newTestClient(t, server)
	got, err := client.Render.Document(context.Background(), polipage.RenderInput{
		Project:  "billing",
		Template: "invoice",
		Data:     map[string]any{"invoiceNumber": "INV-001"},
	})
	if err != nil {
		t.Fatalf("Document err = %v, want nil", err)
	}
	if got.DocumentID != "doc_abc" || got.PageCount != 2 || got.Environment != "sandbox" {
		t.Fatalf("Document = %+v, want {DocumentID:doc_abc, PageCount:2, Environment:sandbox}", got)
	}
}

// renderBodyKeys renders in through a fake API and returns the top-level
// keys of the JSON body the SDK sent.
func renderBodyKeys(t *testing.T, in polipage.RenderInput) map[string]json.RawMessage {
	t.Helper()
	var bodySeen []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodySeen, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	client := newTestClient(t, server)
	if _, err := client.Render.Document(context.Background(), in); err != nil {
		t.Fatalf("Document err = %v", err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(bodySeen, &body); err != nil {
		t.Fatalf("body %s is not a JSON object: %v", bodySeen, err)
	}
	return body
}

func TestRender_Document_bodyHoldsOnlyTheSevenDocumentedFields(t *testing.T) {
	t.Parallel()
	body := renderBodyKeys(t, polipage.RenderInput{
		Project:     "billing",
		Template:    "invoice",
		Data:        map[string]any{"invoiceNumber": "INV-001"},
		Metadata:    polipage.RenderMetadata{"customerId": "cust_1"},
		Format:      polipage.PageFormatA4,
		Orientation: polipage.OrientationLandscape,
		Locale:      "fr-FR",
	})
	want := map[string]string{
		"project":     `"billing"`,
		"template":    `"invoice"`,
		"data":        `{"invoiceNumber":"INV-001"}`,
		"metadata":    `{"customerId":"cust_1"}`,
		"format":      `"A4"`,
		"orientation": `"landscape"`,
		"locale":      `"fr-FR"`,
	}
	if len(body) != len(want) {
		t.Errorf("body keys = %v, want exactly %d documented fields", keysOf(body), len(want))
	}
	for k, v := range want {
		if got := string(body[k]); got != v {
			t.Errorf("body[%q] = %s, want %s", k, got, v)
		}
	}
}

func TestRender_Document_unsetOptionalFieldsAreOmittedNotNull(t *testing.T) {
	t.Parallel()
	body := renderBodyKeys(t, polipage.RenderInput{
		Project:  "billing",
		Template: "invoice",
		Data:     map[string]any{},
	})
	if len(body) != 3 || body["project"] == nil || body["template"] == nil || body["data"] == nil {
		t.Errorf("body keys = %v, want exactly [data project template]", keysOf(body))
	}
}

func keysOf(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func TestRender_Document_decodesAnyEnvironmentName(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, strings.Replace(canonicalDescriptorJSON(), `"environment":"sandbox"`, `"environment":"staging"`, 1))
	}))
	defer server.Close()

	client := newTestClient(t, server)
	doc, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if doc.Environment != "staging" {
		t.Errorf("Environment = %q, want staging", doc.Environment)
	}
}

func TestRender_Document_decodesDiagnostics(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		// sent is the response's "diagnostics", and what the descriptor
		// writes back; "" is a response, and a JSON form, without the field.
		sent string
		want []polipage.Diagnostic
	}{
		{name: "empty list", sent: `[]`, want: []polipage.Diagnostic{}},
		{
			name: "clipped",
			sent: `[{"kind":"clipped","message":"Content was clipped.","elementId":"total"}]`,
			want: []polipage.Diagnostic{{Kind: "clipped", Message: "Content was clipped.", ElementID: "total"}},
		},
		{
			name: "missing asset",
			sent: `[{"kind":"missing-asset","message":"Asset not found.","path":"images/logo.png"}]`,
			want: []polipage.Diagnostic{{Kind: "missing-asset", Message: "Asset not found.", Path: "images/logo.png"}},
		},
		{
			name: "dropped font",
			sent: `[{"kind":"dropped-font","message":"Font was dropped.","path":"fonts/brand.woff2"}]`,
			want: []polipage.Diagnostic{{Kind: "dropped-font", Message: "Font was dropped.", Path: "fonts/brand.woff2"}},
		},
		{
			name: "unknown kind",
			sent: `[{"kind":"a-newer-kind","message":"Something else happened."}]`,
			want: []polipage.Diagnostic{{Kind: "a-newer-kind", Message: "Something else happened."}},
		},
		{name: "no field"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			response := canonicalDescriptorJSON()
			if tc.sent != "" {
				response = strings.Replace(response, `{`, `{"diagnostics":`+tc.sent+`,`, 1)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, response)
			}))
			defer server.Close()

			doc, err := newTestClient(t, server).Render.Document(context.Background(), minimalInput())
			if err != nil {
				t.Fatalf("Document err = %v", err)
			}
			if !reflect.DeepEqual(doc.Diagnostics, tc.want) {
				t.Errorf("Diagnostics = %#v, want %#v", doc.Diagnostics, tc.want)
			}

			raw, err := json.Marshal(doc)
			if err != nil {
				t.Fatalf("Marshal err = %v", err)
			}
			var written map[string]json.RawMessage
			if err := json.Unmarshal(raw, &written); err != nil {
				t.Fatalf("descriptor %s is not a JSON object: %v", raw, err)
			}
			if got := string(written["diagnostics"]); got != tc.sent {
				t.Errorf("written diagnostics = %q, want %q", got, tc.sent)
			}
		})
	}
}

func TestRender_Document_publishInProgressHonoursRetryAfterThenSurfaces(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	var times []time.Time
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		times = append(times, time.Now())
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"error":"PUBLISH_IN_PROGRESS","detail":"A publish is in progress","requestId":"req_pub"}`)
	}))
	defer server.Close()

	var retryEvents []polipage.RetryEvent
	client := newTestClient(t, server,
		option.WithMaxRetries(1),
		option.WithOnRetry(func(e polipage.RetryEvent) { retryEvents = append(retryEvents, e) }),
	)
	_, err := client.Render.Document(context.Background(), minimalInput())

	var pErr *polipage.Error
	if !errors.As(err, &pErr) {
		t.Fatalf("err = %v, want *Error", err)
	}
	if pErr.Code != polipage.ErrCodePublishInProgress || pErr.StatusCode != 503 {
		t.Errorf("err = %+v, want Code=PUBLISH_IN_PROGRESS StatusCode=503", pErr)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("calls = %d, want 2 (initial + MaxRetries=1)", got)
	}
	if len(retryEvents) != 1 || retryEvents[0].DelayMs != 1000 {
		t.Errorf("retry events = %+v, want one with DelayMs=1000 (Retry-After: 1)", retryEvents)
	}
	if gap := times[1].Sub(times[0]); gap < time.Second {
		t.Errorf("gap between attempts = %v, want >= 1s (Retry-After: 1)", gap)
	}
}

func TestRender_Document_4xxNoRetryReturnsTypedError(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", "req_abc")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"code":"VALIDATION_ERROR","message":"data is required"}`)
	}))
	defer server.Close()

	client := newTestClient(t, server)
	_, err := client.Render.Document(context.Background(), minimalInput())
	if err == nil {
		t.Fatal("Document err = nil, want *Error")
	}
	var pErr *polipage.Error
	if !errors.As(err, &pErr) {
		t.Fatalf("errors.As(err, *Error) failed; err = %v", err)
	}
	if pErr.StatusCode != 400 || pErr.Code != "VALIDATION_ERROR" || pErr.RequestID != "req_abc" {
		t.Errorf("err = %+v, want status=400 code=VALIDATION_ERROR requestID=req_abc", pErr)
	}
	if !errors.Is(err, polipage.ErrValidation) {
		t.Error("errors.Is(err, ErrValidation) = false, want true")
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("calls = %d, want 1 (no retry on 4xx)", got)
	}
}

func TestRender_Document_5xxRetriesThenSucceeds(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	client := newTestClient(t, server, option.WithMaxRetries(3))
	res, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if res.DocumentID == "" {
		t.Error("Document result empty after retry success")
	}
	if got := calls.Load(); got != 3 {
		t.Errorf("calls = %d, want 3 (two 502s then success)", got)
	}
}

func TestRender_Document_5xxRetriesExhausted(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := newTestClient(t, server, option.WithMaxRetries(2))
	_, err := client.Render.Document(context.Background(), minimalInput())
	if err == nil {
		t.Fatal("Document err = nil, want *Error")
	}
	if got := calls.Load(); got != 3 { // initial + 2 retries
		t.Errorf("calls = %d, want 3 (initial + MaxRetries=2)", got)
	}
	var pErr *polipage.Error
	if !errors.As(err, &pErr) || pErr.StatusCode != 500 {
		t.Errorf("err = %v, want *Error with StatusCode=500", err)
	}
}

func TestRender_Document_autoGeneratesIdempotencyKeyUUID4(t *testing.T) {
	t.Parallel()
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Idempotency-Key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	client := newTestClient(t, server)
	_, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if len(got) != 36 || got[8] != '-' || got[14] != '4' {
		t.Errorf("Idempotency-Key = %q, want UUID4-shaped", got)
	}
}

func TestRender_Document_customIdempotencyKeyOverridesAuto(t *testing.T) {
	t.Parallel()
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Idempotency-Key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	client := newTestClient(t, server)
	_, err := client.Render.Document(
		context.Background(),
		minimalInput(),
		option.WithIdempotencyKey("inv-INV-001"),
	)
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if got != "inv-INV-001" {
		t.Errorf("Idempotency-Key = %q, want inv-INV-001", got)
	}
}

func TestRender_Document_ctxCancelMapsToAborted(t *testing.T) {
	t.Parallel()
	// The server cancels the caller's ctx once the whole request is in and never answers, so
	// the cancel always lands while the call waits for the answer. It reads the body first:
	// net/http notices the client going away only once the body is read.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		cancel()
		<-r.Context().Done()
	}))
	defer server.Close()

	client := newTestClient(t, server)
	_, err := client.Render.Document(ctx, minimalInput())
	if !errors.Is(err, polipage.ErrAborted) {
		t.Fatalf("err = %v, want errors.Is(..., ErrAborted)", err)
	}
}

func TestNewClient_emptyAPIKeyReturnsErrorOnFirstCall(t *testing.T) {
	t.Parallel()
	// No WithAPIKey: NewClient still returns *Client, but the first method
	// call surfaces *Error{Code: ErrCodeInvalidOptions}.
	client := polipage.NewClient(option.WithBaseURL("https://api.poli.page"))
	_, err := client.Render.Document(context.Background(), minimalInput())
	var pErr *polipage.Error
	if !errors.As(err, &pErr) {
		t.Fatalf("err = %v, want *Error", err)
	}
	if pErr.Code != polipage.ErrCodeInvalidOptions {
		t.Errorf("err.Code = %q, want %q", pErr.Code, polipage.ErrCodeInvalidOptions)
	}
}

func TestRender_Document_onRetryHookFires(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n < 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	var retryEvents []polipage.RetryEvent
	client := newTestClient(t, server, option.WithOnRetry(func(e polipage.RetryEvent) {
		retryEvents = append(retryEvents, e)
	}))
	_, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if len(retryEvents) != 1 {
		t.Fatalf("retry hook fired %d times, want 1", len(retryEvents))
	}
	if retryEvents[0].Attempt != 2 {
		t.Errorf("retry event attempt = %d, want 2", retryEvents[0].Attempt)
	}
	var pErr *polipage.Error
	if !errors.As(retryEvents[0].Reason, &pErr) || pErr.StatusCode != 503 {
		t.Errorf("retry event reason = %v, want *Error{StatusCode:503}", retryEvents[0].Reason)
	}
}

func TestRender_Document_onErrorHookFiresOnceOnTerminalFailure(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"code":"FORBIDDEN","message":"nope"}`)
	}))
	defer server.Close()

	var errorCalls atomic.Int32
	client := newTestClient(t, server, option.WithOnError(func(error) { errorCalls.Add(1) }))
	_, err := client.Render.Document(context.Background(), minimalInput())
	if err == nil {
		t.Fatal("Document err = nil, want *Error")
	}
	if got := errorCalls.Load(); got != 1 {
		t.Errorf("onError fired %d times, want 1", got)
	}
}

func TestRender_Document_largeResponseBodyDoesNotRaceAttemptTimeout(t *testing.T) {
	t.Parallel()
	// Regression: when the response body is large enough to need multiple
	// reads, the per-attempt timeout context must stay live until the whole
	// body is read. Cancelling it too early killed body reads for large
	// responses on the real API.
	big := strings.Repeat("chunk", 120_000) // ~600 KB
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"documentId":  "doc_big",
			"environment": "sandbox",
			"metadata":    map[string]any{"note": big},
		})
	}))
	defer server.Close()

	client := newTestClient(t, server)
	res, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if got, _ := res.Metadata["note"].(string); len(got) != len(big) {
		t.Errorf("metadata note length = %d, want %d", len(got), len(big))
	}
}

// twoHopServer mounts two routes on a single httptest.Server:
//   - POST /v1/render returns a JSON DocumentDescriptor whose
//     presignedPdfUrl points at GET /s3/<docID>.pdf on the same server.
//   - GET /s3/* returns the supplied pdfBytes verbatim.
//
// onRender (optional) sees the parsed body of the POST so individual tests
// can assert on the wire payload without re-implementing the handler.
func twoHopServer(t *testing.T, pdfBytes []byte, onRender func(body []byte)) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	var serverURL string
	mux.HandleFunc("/v1/render", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if onRender != nil {
			onRender(body)
		}
		descriptor := map[string]any{
			"documentId":      "doc_test_abc",
			"organizationId":  "org_test_xyz",
			"projectId":       "proj_001",
			"projectSlug":     "billing",
			"templateId":      "tmpl_001",
			"templateSlug":    "invoice",
			"environment":     "sandbox",
			"apiKeyId":        "key_001",
			"format":          "A4",
			"orientation":     "portrait",
			"locale":          "en-US",
			"pageCount":       2,
			"sizeBytes":       len(pdfBytes),
			"createdAt":       "2026-05-21T10:00:00Z",
			"metadata":        map[string]any{"source": "test"},
			"presignedPdfUrl": serverURL + "/s3/doc_test_abc.pdf",
			"expiresAt":       "2026-05-21T10:15:00Z",
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(descriptor)
	})
	mux.HandleFunc("/s3/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write(pdfBytes)
	})
	server := httptest.NewServer(mux)
	serverURL = server.URL
	t.Cleanup(server.Close)
	return server
}

func TestRender_Document_happyPath(t *testing.T) {
	t.Parallel()
	pdf := []byte("%PDF-1.4\nfake pdf bytes\n%%EOF")
	server := twoHopServer(t, pdf, nil)
	client := newTestClient(t, server)

	doc, err := client.Render.Document(context.Background(), polipage.RenderInput{
		Project: "billing", Template: "invoice",
		Data: map[string]any{"invoiceNumber": "INV-001"},
	})
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if doc.DocumentID != "doc_test_abc" {
		t.Errorf("DocumentID = %q, want doc_test_abc", doc.DocumentID)
	}
	if doc.OrganizationID != "org_test_xyz" {
		t.Errorf("OrganizationID = %q, want org_test_xyz", doc.OrganizationID)
	}
	if doc.Environment != "sandbox" {
		t.Errorf("Environment = %q, want sandbox", doc.Environment)
	}
	if doc.PageCount != 2 || doc.SizeBytes != int64(len(pdf)) {
		t.Errorf("PageCount=%d SizeBytes=%d, want 2/%d", doc.PageCount, doc.SizeBytes, len(pdf))
	}
	if doc.PresignedPDFURL == "" || !strings.Contains(doc.PresignedPDFURL, "/s3/") {
		t.Errorf("PresignedPDFURL = %q, want server-relative s3 URL", doc.PresignedPDFURL)
	}
	// Nullable wire fields decoded to *string.
	if doc.ProjectSlug == nil || *doc.ProjectSlug != "billing" {
		t.Errorf("ProjectSlug = %v, want non-nil pointing to 'billing'", doc.ProjectSlug)
	}
}

func TestRender_Document_preservesNullsAsNilPointers(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"documentId":"doc_1","organizationId":"org_1",
			"projectId":null,"projectSlug":null,"templateId":null,"templateSlug":null,
			"environment":"sandbox","apiKeyId":null,
			"format":"A4","orientation":null,"locale":null,
			"pageCount":1,"sizeBytes":100,"createdAt":"2026-05-21T10:00:00Z",
			"metadata":{},"presignedPdfUrl":"https://s3.example/x","expiresAt":"2026-05-21T10:15:00Z"
		}`)
	}))
	defer server.Close()

	client := newTestClient(t, server)
	doc, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if doc.ProjectID != nil || doc.ProjectSlug != nil || doc.TemplateID != nil || doc.TemplateSlug != nil || doc.Orientation != nil || doc.Locale != nil || doc.APIKeyID != nil {
		t.Errorf("expected nullable fields to be nil pointers, got %+v", doc)
	}
}

func TestRender_Document_metadataAlwaysNonNil(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"documentId":"d","organizationId":"o","environment":"sandbox",
			"format":"A4","pageCount":1,"sizeBytes":1,
			"createdAt":"2026-05-21T10:00:00Z",
			"metadata":null,
			"presignedPdfUrl":"https://x/x","expiresAt":"2026-05-21T10:15:00Z"
		}`)
	}))
	defer server.Close()

	client := newTestClient(t, server)
	doc, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if doc.Metadata == nil {
		t.Fatal("Metadata = nil, want non-nil empty map (server sent null)")
	}
	if len(doc.Metadata) != 0 {
		t.Errorf("Metadata = %v, want empty map", doc.Metadata)
	}
}

func TestRender_Document_emptyProjectRejectedClientSide(t *testing.T) {
	t.Parallel()
	// Defense in depth: an empty Project must fail before any HTTP call
	// with ErrCodeProjectRequiredForDocument.
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := newTestClient(t, server)
	_, err := client.Render.Document(context.Background(), polipage.RenderInput{
		Project: "", Template: "y", Data: map[string]any{},
	})
	if err == nil {
		t.Fatal("Document err = nil, want validation error")
	}
	var pErr *polipage.Error
	if !errors.As(err, &pErr) || pErr.Code != polipage.ErrCodeProjectRequiredForDocument {
		t.Errorf("err = %v, want Code=PROJECT_REQUIRED_FOR_DOCUMENT", err)
	}
	if calls.Load() != 0 {
		t.Error("server received a request; client-side validation should have prevented it")
	}
}

func TestRender_Document_metadataNestedValueRejected(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
	}))
	defer server.Close()

	client := newTestClient(t, server)
	_, err := client.Render.Document(context.Background(), polipage.RenderInput{
		Project: "x", Template: "y", Data: map[string]any{},
		Metadata: polipage.RenderMetadata{
			"nested": map[string]any{"oops": "no nested maps"},
		},
	})
	var pErr *polipage.Error
	if !errors.As(err, &pErr) || pErr.Code != polipage.ErrCodeInvalidOptions {
		t.Errorf("err = %v, want *Error with Code=invalid_options", err)
	}
	if calls.Load() != 0 {
		t.Error("server received a request; metadata validation should be pre-flight")
	}
}

func TestRender_Preview_postsTheInputAndReadsHTMLAndPageCount(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/preview" {
			t.Errorf("request = %s %s, want POST /v1/preview", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Idempotency-Key"); got != "preview-1" {
			t.Errorf("Idempotency-Key = %q, want the per-call preview-1", got)
		}
		body, _ := io.ReadAll(r.Body)
		if want := `{"project":"x","template":"y","data":{}}`; string(body) != want {
			t.Errorf("body = %s, want %s", body, want)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Document-Page-Count", "2")
		_, _ = io.WriteString(w, "<html>preview</html>")
	}))
	defer server.Close()

	got, err := newTestClient(t, server).Render.Preview(context.Background(), minimalInput(), option.WithIdempotencyKey("preview-1"))
	if err != nil {
		t.Fatalf("Preview err = %v", err)
	}
	if want := (polipage.PreviewResult{HTML: "<html>preview</html>", PageCount: 2}); *got != want {
		t.Errorf("Preview = %+v, want %+v", *got, want)
	}
}

func TestRender_Preview_rejectsBadInputBeforeAnyRequest(t *testing.T) {
	t.Parallel()
	nested := minimalInput()
	nested.Metadata = polipage.RenderMetadata{"nested": map[string]any{}}
	noProject := minimalInput()
	noProject.Project = ""

	for name, tc := range map[string]struct {
		input polipage.RenderInput
		code  string
	}{
		"empty project":   {noProject, polipage.ErrCodeProjectRequiredForDocument},
		"nested metadata": {nested, polipage.ErrCodeInvalidOptions},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Error("server received a request")
			}))
			defer server.Close()

			_, err := newTestClient(t, server).Render.Preview(context.Background(), tc.input)
			var pErr *polipage.Error
			if !errors.As(err, &pErr) || pErr.Code != tc.code {
				t.Errorf("err = %v, want *Error with Code=%s", err, tc.code)
			}
		})
	}
}

func TestRender_PDF_twoHopReturnsBytes(t *testing.T) {
	t.Parallel()
	pdf := []byte("%PDF-1.4\nthe content\n%%EOF")
	server := twoHopServer(t, pdf, nil)
	client := newTestClient(t, server)

	got, err := client.Render.PDF(context.Background(), polipage.RenderInput{
		Project: "billing", Template: "invoice",
		Data: map[string]any{},
	})
	if err != nil {
		t.Fatalf("PDF err = %v", err)
	}
	if !bytes.Equal(got, pdf) {
		t.Fatalf("PDF bytes mismatch:\n got %q\nwant %q", got, pdf)
	}
}

func TestRender_PDF_presignedURLFailureMapsToDownloadFailed(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	var serverURL string
	mux.HandleFunc("/v1/render", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"documentId":"d","organizationId":"o","environment":"sandbox",
			"format":"A4","pageCount":1,"sizeBytes":1,
			"createdAt":"2026-05-21T10:00:00Z","metadata":{},
			"presignedPdfUrl":"`+serverURL+`/s3/expired",
			"expiresAt":"2026-05-21T10:15:00Z"
		}`)
	})
	mux.HandleFunc("/s3/expired", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	serverURL = server.URL

	client := newTestClient(t, server)
	_, err := client.Render.PDF(context.Background(), minimalInput())
	var pErr *polipage.Error
	if !errors.As(err, &pErr) || pErr.Code != polipage.ErrCodeDownloadFailed {
		t.Fatalf("err = %v, want Code=DOWNLOAD_FAILED", err)
	}
	if pErr.StatusCode != 403 {
		t.Errorf("StatusCode = %d, want 403", pErr.StatusCode)
	}
}

func TestRender_PDFStream_returnsReadableBody(t *testing.T) {
	t.Parallel()
	pdf := []byte("%PDF-stream content")
	server := twoHopServer(t, pdf, nil)
	client := newTestClient(t, server)

	body, err := client.Render.PDFStream(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("PDFStream err = %v", err)
	}
	defer func() { _ = body.Close() }()
	got, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("read body err = %v", err)
	}
	if !bytes.Equal(got, pdf) {
		t.Fatalf("stream bytes mismatch:\n got %q\nwant %q", got, pdf)
	}
}

func TestDocumentDescriptor_DownloadPDF_succeeds(t *testing.T) {
	t.Parallel()
	pdf := []byte("%PDF-from-descriptor")
	server := twoHopServer(t, pdf, nil)
	client := newTestClient(t, server)

	doc, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	got, err := doc.DownloadPDF(context.Background())
	if err != nil {
		t.Fatalf("DownloadPDF err = %v", err)
	}
	if !bytes.Equal(got, pdf) {
		t.Fatalf("download bytes mismatch:\n got %q\nwant %q", got, pdf)
	}
}

func TestRender_Document_perCallWithRequestTimeoutOverridesClient(t *testing.T) {
	t.Parallel()
	// Slow server: 1s response. Client timeout is generous (60s default),
	// but the per-call WithRequestTimeout of 50ms must fire first.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(1 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer server.Close()

	client := newTestClient(t, server, option.WithMaxRetries(0))
	_, err := client.Render.Document(
		context.Background(),
		minimalInput(),
		option.WithRequestTimeout(50*time.Millisecond),
	)
	if !errors.Is(err, polipage.ErrTimeout) {
		t.Fatalf("err = %v, want errors.Is(..., ErrTimeout)", err)
	}
}

func TestRender_Document_perCallWithHeaderAttachesHeader(t *testing.T) {
	t.Parallel()
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Trace-Id")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	client := newTestClient(t, server)
	_, err := client.Render.Document(
		context.Background(),
		minimalInput(),
		option.WithHeader("X-Trace-Id", "trace-abc-123"),
	)
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if got != "trace-abc-123" {
		t.Errorf("X-Trace-Id = %q, want trace-abc-123", got)
	}
}

func TestRender_Document_constructionWithHeaderAppliesToEveryRequest(t *testing.T) {
	t.Parallel()
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("X-Tenant"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	client := newTestClient(t, server, option.WithHeader("X-Tenant", "tenant-42"))
	for i := 0; i < 2; i++ {
		if _, err := client.Render.Document(context.Background(), minimalInput()); err != nil {
			t.Fatalf("Document err = %v", err)
		}
	}
	for i, h := range seen {
		if h != "tenant-42" {
			t.Errorf("seen[%d] = %q, want tenant-42", i, h)
		}
	}
}

func TestRender_Document_perCallHeaderOverridesConstructionHeader(t *testing.T) {
	t.Parallel()
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Env")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	client := newTestClient(t, server, option.WithHeader("X-Env", "production"))
	_, err := client.Render.Document(
		context.Background(),
		minimalInput(),
		option.WithHeader("X-Env", "staging"), // per-call wins
	)
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if got != "staging" {
		t.Errorf("X-Env = %q, want staging (per-call overrides construction)", got)
	}
}

func TestRender_Document_onRequestHookFires(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	var events []polipage.RequestEvent
	client := newTestClient(t, server, option.WithOnRequest(func(e polipage.RequestEvent) {
		events = append(events, e)
	}))
	_, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("OnRequest fired %d times, want 1", len(events))
	}
	if events[0].Method != "POST" {
		t.Errorf("event.Method = %q, want POST", events[0].Method)
	}
	if !strings.HasSuffix(events[0].URL, "/v1/render") {
		t.Errorf("event.URL = %q, want suffix /v1/render", events[0].URL)
	}
	if events[0].Attempt != 1 {
		t.Errorf("event.Attempt = %d, want 1", events[0].Attempt)
	}
}

func TestRender_Document_onRequestFiresPerAttempt(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	var attempts []int
	client := newTestClient(t, server,
		option.WithMaxRetries(3),
		option.WithOnRequest(func(e polipage.RequestEvent) {
			attempts = append(attempts, e.Attempt)
		}),
	)
	_, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if got := attempts; len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Errorf("attempts = %v, want [1 2 3]", got)
	}
}

func TestRender_Document_onResponseHookFires(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", "req_xyz")
		// ~5ms response so DurationMs is non-zero.
		time.Sleep(5 * time.Millisecond)
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	var events []polipage.ResponseEvent
	client := newTestClient(t, server, option.WithOnResponse(func(e polipage.ResponseEvent) {
		events = append(events, e)
	}))
	_, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("OnResponse fired %d times, want 1", len(events))
	}
	if events[0].Status != 200 {
		t.Errorf("event.Status = %d, want 200", events[0].Status)
	}
	if events[0].RequestID != "req_xyz" {
		t.Errorf("event.RequestID = %q, want req_xyz", events[0].RequestID)
	}
	if events[0].DurationMs < 1 {
		t.Errorf("event.DurationMs = %d, want >= 1", events[0].DurationMs)
	}
}

func TestRender_Document_onResponseDoesNotFireOn5xx(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	var calls atomic.Int32
	client := newTestClient(t, server,
		option.WithMaxRetries(0),
		option.WithOnResponse(func(polipage.ResponseEvent) { calls.Add(1) }),
	)
	_, _ = client.Render.Document(context.Background(), minimalInput())
	if got := calls.Load(); got != 0 {
		t.Errorf("OnResponse fired %d times on 5xx, want 0", got)
	}
}

func TestRender_Document_onRequestOnResponsePanicsRecovered(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	client := newTestClient(t, server,
		option.WithOnRequest(func(polipage.RequestEvent) { panic("boom-req") }),
		option.WithOnResponse(func(polipage.ResponseEvent) { panic("boom-resp") }),
	)
	res, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v (hook panic should be recovered)", err)
	}
	if res.DocumentID == "" {
		t.Error("Document returned empty result despite successful response")
	}
}

func TestRender_Document_hookPanicDoesNotBreakRequest(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, canonicalDescriptorJSON())
	}))
	defer server.Close()

	client := newTestClient(t, server,
		option.WithOnRetry(func(polipage.RetryEvent) { panic("boom") }),
		option.WithOnError(func(error) { panic("boom") }),
	)
	res, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v (hook panic should be recovered)", err)
	}
	if res.DocumentID == "" {
		t.Error("Document returned empty result despite successful response")
	}
}

func TestDocumentDescriptor_DownloadPDF_perCallTimeoutFires(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	var serverURL string
	mux.HandleFunc("/v1/render", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"documentId":"d","organizationId":"o","environment":"sandbox",
			"format":"A4","pageCount":1,"sizeBytes":1,
			"createdAt":"2026-05-21T10:00:00Z","metadata":{},
			"presignedPdfUrl":"`+serverURL+`/s3/slow",
			"expiresAt":"2026-05-21T10:15:00Z"
		}`)
	})
	mux.HandleFunc("/s3/slow", func(w http.ResponseWriter, r *http.Request) {
		// Slow S3 — 1s response. Per-call WithDownloadTimeout=50ms must fire first.
		select {
		case <-time.After(1 * time.Second):
		case <-r.Context().Done():
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	serverURL = server.URL

	client := newTestClient(t, server)
	doc, err := client.Render.Document(context.Background(), minimalInput())
	if err != nil {
		t.Fatalf("Document err = %v", err)
	}

	_, err = doc.DownloadPDF(context.Background(), option.WithDownloadTimeout(50*time.Millisecond))
	var pErr *polipage.Error
	if !errors.As(err, &pErr) || pErr.Code != polipage.ErrCodeDownloadFailed {
		t.Fatalf("err = %v, want *Error with Code=DOWNLOAD_FAILED", err)
	}
}
