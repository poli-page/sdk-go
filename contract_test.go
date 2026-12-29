package polipage_test

// Conformance with the Poli Page API contract (https://github.com/poli-page/api-contract).
//
// CI copies the pinned contract.json with the poli-page/api-contract action and sets
// POLI_CONTRACT to its path. Every `kind: "sdk"` case runs against a local HTTP server that
// answers the case's responses in order and records each request; the test then compares the
// recorded requests, the OnRequest / OnRetry events and the normalized result with the case's
// `expect`. Timing is checked as lower bounds, measured on the server.
//
// Every case must pass: the run fails unless the ids that passed are all the contract's sdk ids
// (without the cancellation cases, if policy.cancellationSdks did not list this SDK). There is no
// skip list.
//
// Locally: `POLI_CONTRACT=/path/to/contract.json go test -run TestContract .`. Without it the
// test fails. A `-run` or `-skip` filter with a "/" runs a part of the cases, so the
// all-passed check is not made then.
//
// TestContractCensus runs the mirror's census/census.py, which compares the public methods,
// params and error codes of the files surface.map names with the contract. It downloads it at
// the commit api-contract.pin names and needs Python 3.9+ and the network.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/internal/clientconfig"
	"github.com/poli-page/sdk-go/internal/contractpin"
	"github.com/poli-page/sdk-go/option"
)

// contractFormatVersion is the contract.json layout this file reads (README of
// poli-page/api-contract).
const contractFormatVersion = 6

// contractSDKName is this SDK's name in policy.cancellationSdks.
const contractSDKName = "go"

// contractTestAPIKey is the client's key when a case sets no apiKey.
const contractTestAPIKey = "pp_sandbox_00000000000000000000000000000000"

// contractCaseTimeout bounds one case; the slowest (a 2 s Retry-After date) takes about 2 s.
const contractCaseTimeout = 30 * time.Second

// contractNormalizations are the policy.normalizations ids this file applies; each must still
// be listed by the contract.
var contractNormalizations = []string{
	"N-STATUS-NULL",
	"N-REQID-NULL",
	"N-BYTES",
	"N-DELETE-NULL",
	"N-THUMBS-ARRAY",
	"N-PREVIEW",
	"N-IDENTITY",
	"N-DESCRIPTOR",
	"N-PROOF",
	"N-VERIFY",
	"N-DURATION-MS",
}

// descriptorFields are the DocumentDescriptor fields of sdk-specification.md §7.1
// (N-DESCRIPTOR).
var descriptorFields = []string{
	"documentId", "organizationId", "projectId", "projectSlug", "templateId", "templateSlug",
	"environment", "apiKeyId", "format", "orientation", "locale", "pageCount", "sizeBytes", "sha256",
	"createdAt", "metadata", "presignedPdfUrl", "expiresAt", "deleteAfter", "storage", "diagnostics",
}

var (
	placeholderPattern = regexp.MustCompile(`\{\{([^}]*)\}\}`)
	httpDatePattern    = regexp.MustCompile(`^httpDate\+(\d+)$`)
	uuidV4Pattern      = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
)

// ---------------------------------------------------------------------------
// Contract format 6
// ---------------------------------------------------------------------------

type contractFile struct {
	FormatVersion int               `json:"formatVersion"`
	Policy        contractPolicy    `json:"policy"`
	Cases         []json.RawMessage `json:"cases"`
}

type contractPolicy struct {
	CancellationSdks []string         `json:"cancellationSdks"`
	Defaults         contractDefaults `json:"defaults"`
	Normalizations   []string         `json:"normalizations"`
}

// contractDefaults are the settings of a client given none (formatVersion 6).
type contractDefaults struct {
	BaseURL      string `json:"baseUrl"`
	MaxRetries   int    `json:"maxRetries"`
	RetryDelayMs int64  `json:"retryDelayMs"`
	TimeoutMs    int64  `json:"timeoutMs"`
}

type caseHeader struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Requires string `json:"requires"`
}

type sdkCase struct {
	Kind     string  `json:"kind"`
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Requires string  `json:"requires"`
	APIKey   *string `json:"apiKey"`
	// Options is nil when the client is given none of them (formatVersion 6).
	Options *struct {
		MaxRetries   int `json:"maxRetries"`
		RetryDelayMs int `json:"retryDelayMs"`
		TimeoutMs    int `json:"timeoutMs"`
	} `json:"options"`
	Call struct {
		Method        string            `json:"method"`
		Args          []json.RawMessage `json:"args"`
		CancelAfterMs *int              `json:"cancelAfterMs"`
	} `json:"call"`
	Responses []mockStep `json:"responses"`
	Expect    struct {
		Requests []map[string]any `json:"requests"`
		Events   []map[string]any `json:"events"`
		Result   any              `json:"result"`
		// MinCallMs is a lower bound on the call's duration (formatVersion 2).
		MinCallMs *int `json:"minCallMs"`
	} `json:"expect"`
	StopAfterRetryEvents *int `json:"stopAfterRetryEvents"`
}

type mockStep struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	JSON    json.RawMessage   `json:"json"`
	Text    *string           `json:"text"`
	Base64  *string           `json:"base64"`
	Fault   string            `json:"fault"`
}

func loadContract(path string) (*contractFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var probe struct {
		FormatVersion *int `json:"formatVersion"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, fmt.Errorf("%s is not JSON: %w", path, err)
	}
	if probe.FormatVersion == nil {
		return nil, fmt.Errorf("%s is not a contract.json: it has no formatVersion", path)
	}
	if *probe.FormatVersion != contractFormatVersion {
		return nil, fmt.Errorf("contract.json formatVersion %d is not supported (this test reads format %d): update contract_test.go",
			*probe.FormatVersion, contractFormatVersion)
	}
	var c contractFile
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &c, nil
}

// requireContract reads the contract POLI_CONTRACT names; without it the test fails.
func requireContract(t *testing.T) *contractFile {
	t.Helper()
	path := os.Getenv("POLI_CONTRACT")
	if path == "" {
		t.Fatal(`POLI_CONTRACT is not set: give it the path of the contract.json pinned in api-contract.pin (in CI, the output "path" of the poli-page/api-contract action)`)
	}
	contract, err := loadContract(path)
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

// decodeSdkCase decodes one case strictly: a field this file does not know fails the case
// instead of being ignored. The known requirements are "cancellation" (policy.cancellationSdks
// says who runs it) and "localProjectCheck" (the SDKs that reject an empty project before any
// request, this one among them).
func decodeSdkCase(raw json.RawMessage) (*sdkCase, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var c sdkCase
	if err := dec.Decode(&c); err != nil {
		return nil, err
	}
	switch c.Requires {
	case "", "cancellation", "localProjectCheck":
	default:
		return nil, fmt.Errorf("unknown case requirement %q", c.Requires)
	}
	for i, step := range c.Responses {
		bodies := 0
		if step.JSON != nil {
			bodies++
		}
		if step.Text != nil {
			bodies++
		}
		if step.Base64 != nil {
			bodies++
		}
		switch {
		case step.Fault != "" && step.Fault != "drop" && step.Fault != "hang":
			return nil, fmt.Errorf("responses[%d]: unknown fault %q", i, step.Fault)
		case step.Fault != "" && (bodies > 0 || step.Status != 0 || step.Headers != nil):
			return nil, fmt.Errorf("responses[%d]: a fault has no status, headers or body", i)
		case step.Fault == "" && step.Status == 0:
			return nil, fmt.Errorf("responses[%d]: no status", i)
		case bodies > 1:
			return nil, fmt.Errorf("responses[%d]: more than one of json, text, base64", i)
		}
		if step.Base64 != nil {
			if _, err := base64.StdEncoding.DecodeString(*step.Base64); err != nil {
				return nil, fmt.Errorf("responses[%d].base64: %w", i, err)
			}
		}
	}
	return &c, nil
}

// ---------------------------------------------------------------------------
// Placeholders: {{mock}}, {{httpDate+N}}
// ---------------------------------------------------------------------------

func substituteString(s, mock string) (string, error) {
	var bad error
	out := placeholderPattern.ReplaceAllStringFunc(s, func(match string) string {
		name := match[2 : len(match)-2]
		if name == "mock" {
			return mock
		}
		if m := httpDatePattern.FindStringSubmatch(name); m != nil {
			secs, err := strconv.Atoi(m[1])
			if err != nil {
				bad = fmt.Errorf("placeholder %s: %w", match, err)
				return match
			}
			// An HTTP-date has whole seconds: round to the nearest one.
			at := time.Now().Add(time.Duration(secs) * time.Second).Round(time.Second)
			return at.UTC().Format(http.TimeFormat)
		}
		bad = fmt.Errorf("unknown contract placeholder %s", match)
		return match
	})
	return out, bad
}

// substitute replaces the placeholders of every string in a decoded JSON value.
func substitute(v any, mock string) (any, error) {
	switch x := v.(type) {
	case string:
		return substituteString(x, mock)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			s, err := substitute(item, mock)
			if err != nil {
				return nil, err
			}
			out[i] = s
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, item := range x {
			s, err := substitute(item, mock)
			if err != nil {
				return nil, err
			}
			out[k] = s
		}
		return out, nil
	default:
		return v, nil
	}
}

// ---------------------------------------------------------------------------
// Mock server
// ---------------------------------------------------------------------------

type recordedRequest struct {
	method string
	path   string
	header http.Header
	body   []byte
	at     time.Time // monotonic arrival time
}

type mockServer struct {
	srv   *httptest.Server
	steps []mockStep
	done  chan struct{}

	mu       sync.Mutex
	requests []recordedRequest
	problems []string
}

func startMockServer(steps []mockStep) *mockServer {
	m := &mockServer{steps: steps, done: make(chan struct{})}
	m.srv = httptest.NewUnstartedServer(http.HandlerFunc(m.serve))
	// One connection per request, because this mock serves the API and the presigned download
	// on one origin, where production storage (S3) is another host. With keep-alive the
	// download would reuse the render's connection, and net/http's Transport resends a bodyless
	// GET once when a reused connection dies before any answer: `download.network` would see a
	// request the SDK never made. That resend is safe for a GET and accepted. The SDK makes its
	// POSTs non-replayable; retry_test.go (TestRetry_postIsNeverResentByTheTransport) covers that
	// with keep-alive on.
	m.srv.Config.SetKeepAlivesEnabled(false)
	m.srv.Start()
	return m
}

func (m *mockServer) origin() string { return m.srv.URL }

func (m *mockServer) recorded() []recordedRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.requests)
}

func (m *mockServer) serverProblems() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.problems)
}

func (m *mockServer) close() {
	close(m.done)
	m.srv.CloseClientConnections()
	m.srv.Close()
}

func (m *mockServer) serve(w http.ResponseWriter, r *http.Request) {
	at := time.Now()
	body, _ := io.ReadAll(r.Body)
	m.mu.Lock()
	m.requests = append(m.requests, recordedRequest{
		method: r.Method,
		path:   r.RequestURI,
		header: r.Header.Clone(),
		body:   body,
		at:     at,
	})
	index := len(m.requests) - 1
	m.mu.Unlock()

	if index >= len(m.steps) {
		// More requests than the case has answers: the request list shows it.
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(599)
		_, _ = w.Write([]byte(`{"error":"MOCK_EXHAUSTED"}`))
		return
	}
	step := m.steps[index]
	switch step.Fault {
	case "drop":
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
				return
			}
		}
		m.problem("cannot drop the connection of request %d", index+1)
	case "hang":
		select {
		case <-r.Context().Done():
		case <-m.done:
		}
	default:
		if err := m.answer(w, step); err != nil {
			m.problem("answer %d: %v", index+1, err)
		}
	}
}

func (m *mockServer) problem(format string, args ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.problems = append(m.problems, fmt.Sprintf(format, args...))
}

func (m *mockServer) answer(w http.ResponseWriter, step mockStep) error {
	origin := m.origin()
	for name, value := range step.Headers {
		v, err := substituteString(value, origin)
		if err != nil {
			return err
		}
		w.Header().Set(name, v)
	}
	var body []byte
	switch {
	case step.JSON != nil:
		var decoded any
		if err := json.Unmarshal(step.JSON, &decoded); err != nil {
			return err
		}
		substituted, err := substitute(decoded, origin)
		if err != nil {
			return err
		}
		if body, err = json.Marshal(substituted); err != nil {
			return err
		}
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", "application/json")
		}
	case step.Text != nil:
		body = []byte(*step.Text)
	case step.Base64 != nil:
		body, _ = base64.StdEncoding.DecodeString(*step.Base64)
	}
	w.WriteHeader(step.Status)
	_, err := w.Write(body)
	return err
}

// ---------------------------------------------------------------------------
// Calling the SDK
// ---------------------------------------------------------------------------

func decodeArg(args []json.RawMessage, index int, into any) error {
	dec := json.NewDecoder(bytes.NewReader(args[index]))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("call.args[%d]: %w", index, err)
	}
	return nil
}

func argCount(args []json.RawMessage, minArgs, maxArgs int) error {
	if len(args) < minArgs || len(args) > maxArgs {
		return fmt.Errorf("call.args has %d values, want %d to %d", len(args), minArgs, maxArgs)
	}
	return nil
}

// invoke calls method with args. callErr is the SDK's error; setupErr a case the test cannot run.
func invoke(ctx context.Context, client *polipage.Client, method string, args []json.RawMessage) (value any, callErr, setupErr error) {
	switch method {
	case "render.pdf", "render.pdfStream", "render.document", "render.preview":
		if err := argCount(args, 1, 1); err != nil {
			return nil, nil, err
		}
		var in polipage.RenderInput
		if err := decodeArg(args, 0, &in); err != nil {
			return nil, nil, err
		}
		switch method {
		case "render.pdf":
			pdf, err := client.Render.PDF(ctx, in)
			if err != nil {
				return nil, err, nil
			}
			return normalizeBytes(pdf), nil, nil
		case "render.pdfStream":
			stream, err := client.Render.PDFStream(ctx, in)
			if err != nil {
				return nil, err, nil
			}
			defer func() { _ = stream.Close() }()
			pdf, err := io.ReadAll(stream)
			if err != nil {
				return nil, err, nil
			}
			return normalizeBytes(pdf), nil, nil
		case "render.preview":
			preview, err := client.Render.Preview(ctx, in)
			if err != nil {
				return nil, err, nil
			}
			return normalizePreview(preview.HTML, preview.PageCount), nil, nil
		default:
			doc, err := client.Render.Document(ctx, in)
			if err != nil {
				return nil, err, nil
			}
			v, err := normalizeDescriptor(doc)
			return v, nil, err
		}
	case "documents.proof":
		if err := argCount(args, 1, 1); err != nil {
			return nil, nil, err
		}
		var id string
		if err := decodeArg(args, 0, &id); err != nil {
			return nil, nil, err
		}
		proof, err := client.Documents.Proof(ctx, id)
		if err != nil {
			return nil, err, nil
		}
		// N-PROOF: the typed result keeps the fields of §7.7 only.
		v, err := jsonValue(proof)
		return v, nil, err
	case "documents.verify":
		if err := argCount(args, 1, 1); err != nil {
			return nil, nil, err
		}
		var hash string
		if err := decodeArg(args, 0, &hash); err != nil {
			return nil, nil, err
		}
		verified, err := client.Documents.Verify(ctx, hash)
		if err != nil {
			return nil, err, nil
		}
		// N-VERIFY: the typed result keeps the fields of §7.8 only; Matches is never nil.
		v, err := jsonValue(verified)
		return v, nil, err
	case "documents.get", "documents.preview", "documents.delete":
		if err := argCount(args, 1, 1); err != nil {
			return nil, nil, err
		}
		var id string
		if err := decodeArg(args, 0, &id); err != nil {
			return nil, nil, err
		}
		switch method {
		case "documents.get":
			doc, err := client.Documents.Get(ctx, id)
			if err != nil {
				return nil, err, nil
			}
			v, err := normalizeDescriptor(doc)
			return v, nil, err
		case "documents.preview":
			preview, err := client.Documents.Preview(ctx, id)
			if err != nil {
				return nil, err, nil
			}
			return normalizePreview(preview.HTML, preview.PageCount), nil, nil
		default:
			if err := client.Documents.Delete(ctx, id); err != nil {
				return nil, err, nil
			}
			return nil, nil, nil // N-DELETE-NULL
		}
	case "documents.thumbnails":
		if err := argCount(args, 1, 2); err != nil {
			return nil, nil, err
		}
		var id string
		if err := decodeArg(args, 0, &id); err != nil {
			return nil, nil, err
		}
		var options polipage.ThumbnailOptions
		if len(args) > 1 {
			if err := decodeArg(args, 1, &options); err != nil {
				return nil, nil, err
			}
		}
		thumbs, err := client.Documents.Thumbnails(ctx, id, options)
		if err != nil {
			return nil, err, nil
		}
		// N-THUMBS-ARRAY: the SDK already returns the unwrapped slice.
		v, err := jsonValue(thumbs)
		return v, nil, err
	case "auth.whoami":
		if err := argCount(args, 0, 0); err != nil {
			return nil, nil, err
		}
		identity, err := client.Auth.Whoami(ctx)
		if err != nil {
			return nil, err, nil
		}
		// N-IDENTITY: the typed result keeps the fields of §7.9 only.
		v, err := jsonValue(identity)
		return v, nil, err
	default:
		return nil, nil, fmt.Errorf("unknown SDK method in the contract: %s", method)
	}
}

// jsonValue turns v into its decoded-JSON form, the form the contract's values are read in.
func jsonValue(v any) (any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// normalizeBytes is N-BYTES.
func normalizeBytes(data []byte) any {
	sum := sha256.Sum256(data)
	return map[string]any{"sha256": hex.EncodeToString(sum[:]), "length": float64(len(data))}
}

// normalizePreview is N-PREVIEW.
func normalizePreview(html string, pageCount int) any {
	return map[string]any{"html": html, "pageCount": float64(pageCount)}
}

// normalizeDescriptor is N-DESCRIPTOR.
func normalizeDescriptor(doc *polipage.DocumentDescriptor) (any, error) {
	v, err := jsonValue(doc)
	if err != nil {
		return nil, err
	}
	fields, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("descriptor is not a JSON object: %v", v)
	}
	out := make(map[string]any, len(descriptorFields))
	for _, name := range descriptorFields {
		if value, ok := fields[name]; ok {
			out[name] = value
		}
	}
	// A storage the API did not send (empty here) is left out, and a null deleteAfter with it.
	if out["storage"] == "" {
		delete(out, "storage")
		if out["deleteAfter"] == nil {
			delete(out, "deleteAfter")
		}
	}
	return out, nil
}

// normalizeError is N-STATUS-NULL and N-REQID-NULL. An error that is not a *polipage.Error
// shows up in the diff.
func normalizeError(err error) map[string]any {
	var pErr *polipage.Error
	if !errors.As(err, &pErr) {
		return map[string]any{
			"code": "not a *polipage.Error", "status": nil,
			"message": fmt.Sprintf("%T: %v", err, err), "requestId": nil,
			"retryable": false, "isAuthError": false, "isRateLimitError": false,
			"isValidationError": false, "isNetworkError": false,
		}
	}
	var status, requestID any
	if pErr.StatusCode != 0 {
		status = float64(pErr.StatusCode)
	}
	if pErr.RequestID != "" {
		requestID = pErr.RequestID
	}
	return map[string]any{
		"code":              pErr.Code,
		"status":            status,
		"message":           pErr.Message,
		"requestId":         requestID,
		"retryable":         pErr.IsRetryable(),
		"isAuthError":       pErr.IsAuthError(),
		"isRateLimitError":  pErr.IsRateLimitError(),
		"isValidationError": pErr.IsValidationError(),
		"isNetworkError":    pErr.IsNetworkError(),
	}
}

// ---------------------------------------------------------------------------
// Running and comparing one case
// ---------------------------------------------------------------------------

type observedEvent struct {
	kind    string
	attempt int
	delayMs float64
}

// describeRequests returns the recorded requests in the shape of expect.requests. A field that
// breaks the expectation keeps the observed value, so the diff shows it.
func describeRequests(recorded []recordedRequest, expected []map[string]any, apiKey string) []any {
	out := make([]any, 0, len(recorded))
	firstKey := ""
	for i, req := range recorded {
		var want map[string]any
		if i < len(expected) {
			want = expected[i]
		}
		auth := "none"
		if values, ok := req.header["Authorization"]; ok {
			auth = "unexpected Authorization: " + strings.Join(values, ", ")
			if len(values) == 1 && values[0] == "Bearer "+apiKey {
				auth = "bearer"
			}
		}
		idempotencyKey := "absent"
		if values, ok := req.header["Idempotency-Key"]; ok {
			key := strings.Join(values, ", ")
			switch {
			case !uuidV4Pattern.MatchString(key):
				idempotencyKey = "not a lowercase UUID v4: " + key
			case firstKey == "" || key == firstKey:
				firstKey = key
				idempotencyKey = "stable"
			default:
				idempotencyKey = "changed: " + firstKey + " then " + key
			}
		}
		item := map[string]any{
			"method":         req.method,
			"path":           req.path,
			"auth":           auth,
			"idempotencyKey": idempotencyKey,
		}
		if _, ok := want["json"]; ok {
			var body any
			if err := json.Unmarshal(req.body, &body); err != nil {
				item["json"] = "body is not JSON: " + string(req.body)
			} else {
				item["json"] = body
			}
		}
		if headers, ok := want["headers"].(map[string]any); ok {
			item["headers"] = describeHeaders(req.header, headers)
		}
		if minGap, ok := want["minGapMsBefore"].(float64); ok {
			gap := 0.0
			if i > 0 {
				// N-DURATION-MS: the gap is compared in integer milliseconds.
				gap = math.Round(float64(req.at.Sub(recorded[i-1].at)) / float64(time.Millisecond))
			}
			if gap >= minGap {
				item["minGapMsBefore"] = minGap
			} else {
				item["minGapMsBefore"] = fmt.Sprintf("only %.0f ms", gap)
			}
		}
		out = append(out, item)
	}
	return out
}

// describeHeaders returns want when every header it names is sent with a value matching its
// regular expression (formatVersion 6); otherwise the failing ones show what was sent.
func describeHeaders(sent http.Header, want map[string]any) map[string]any {
	out := make(map[string]any, len(want))
	for name, expected := range want {
		out[name] = expected
		pattern, isString := expected.(string)
		re, err := regexp.Compile(pattern)
		values := sent.Values(name)
		value := strings.Join(values, ", ")
		switch {
		case !isString || err != nil:
			out[name] = fmt.Sprintf("not a regular expression: %v", expected)
		case len(values) == 0:
			out[name] = "not sent"
		case !re.MatchString(value):
			out[name] = "sent " + value
		// The contract's expression accepts any SDK's name.
		case strings.EqualFold(name, "User-Agent") && !strings.HasPrefix(value, "poli-page-sdk-"+contractSDKName+"/"):
			out[name] = "another SDK's: " + value
		}
	}
	return out
}

// describeEvents returns the observed events, a delay inside an expected range shown as that
// range.
func describeEvents(observed []observedEvent, expected []map[string]any) []any {
	out := make([]any, 0, len(observed))
	for i, event := range observed {
		item := map[string]any{"type": event.kind, "attempt": float64(event.attempt)}
		if event.kind == "retry" {
			// N-DURATION-MS
			delay := math.Round(event.delayMs)
			item["delayMs"] = delay
			if i < len(expected) {
				if want, ok := expected[i]["delayMs"].(map[string]any); ok {
					lo, loOK := want["min"].(float64)
					hi, hiOK := want["max"].(float64)
					if loOK && hiOK && delay >= lo && delay < hi {
						item["delayMs"] = want
					}
				}
			}
		}
		out = append(out, item)
	}
	return out
}

// expectedPrefix cuts the expectations at the stopAfterRetryEvents-th retry event, when the
// case sets one.
func expectedPrefix(c *sdkCase) (events, requests []map[string]any, checkResult bool, err error) {
	if c.StopAfterRetryEvents == nil {
		return c.Expect.Events, c.Expect.Requests, true, nil
	}
	retries := 0
	for i, event := range c.Expect.Events {
		if event["type"] == "retry" {
			retries++
			if retries == *c.StopAfterRetryEvents {
				events = c.Expect.Events[:i+1]
				attempts := 0
				for _, e := range events {
					if e["type"] == "request" {
						attempts++
					}
				}
				if attempts > len(c.Expect.Requests) {
					return nil, nil, false, fmt.Errorf("stopAfterRetryEvents %d: more request events than requests", *c.StopAfterRetryEvents)
				}
				return events, c.Expect.Requests[:attempts], false, nil
			}
		}
	}
	return nil, nil, false, fmt.Errorf("stopAfterRetryEvents %d: the case has fewer retries", *c.StopAfterRetryEvents)
}

func toAnySlice(items []map[string]any) []any {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = item
	}
	return out
}

func compare(label string, got, want any) string {
	if reflect.DeepEqual(got, want) {
		return ""
	}
	gotJSON, _ := json.MarshalIndent(got, "  ", "  ")
	wantJSON, _ := json.MarshalIndent(want, "  ", "  ")
	return fmt.Sprintf("%s differ\n  want: %s\n  got:  %s", label, wantJSON, gotJSON)
}

// runCase runs one case and returns what did not match; empty means the case passes.
func runCase(c *sdkCase) []string {
	server := startMockServer(c.Responses)
	apiKey := contractTestAPIKey
	if c.APIKey != nil {
		apiKey = *c.APIKey
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	var events []observedEvent
	retries := 0
	var settings []option.RequestOption
	if c.Options != nil {
		settings = []option.RequestOption{
			option.WithMaxRetries(c.Options.MaxRetries),
			option.WithRetryDelay(time.Duration(c.Options.RetryDelayMs) * time.Millisecond),
			option.WithTimeout(time.Duration(c.Options.TimeoutMs) * time.Millisecond),
		}
	}
	client := polipage.NewClient(append(settings,
		option.WithAPIKey(apiKey),
		option.WithBaseURL(server.origin()),
		option.WithOnRequest(func(e polipage.RequestEvent) {
			mu.Lock()
			defer mu.Unlock()
			events = append(events, observedEvent{kind: "request", attempt: e.Attempt})
		}),
		option.WithOnRetry(func(e polipage.RetryEvent) {
			mu.Lock()
			defer mu.Unlock()
			events = append(events, observedEvent{kind: "retry", attempt: e.Attempt, delayMs: e.DelayMs})
			retries++
			if c.StopAfterRetryEvents != nil && retries == *c.StopAfterRetryEvents {
				cancel()
			}
		}),
	)...)
	if c.Call.CancelAfterMs != nil {
		timer := time.AfterFunc(time.Duration(*c.Call.CancelAfterMs)*time.Millisecond, cancel)
		defer timer.Stop()
	}

	type outcome struct {
		value             any
		callErr, setupErr error
	}
	finished := make(chan outcome, 1)
	// The clock starts once the mock listens and the client is built, right before the call,
	// and stops when the call has returned or failed (for pdfStream, once the stream is read).
	// time.Now carries a monotonic reading, which Sub uses.
	started := time.Now()
	var elapsed time.Duration
	go func() {
		value, callErr, setupErr := invoke(ctx, client, c.Call.Method, c.Call.Args)
		elapsed = time.Since(started)
		finished <- outcome{value, callErr, setupErr}
	}()
	var got outcome
	select {
	case got = <-finished:
	case <-time.After(contractCaseTimeout):
		cancel()
		server.close()
		return []string{fmt.Sprintf("the call did not return within %v", contractCaseTimeout)}
	}
	server.close()
	if got.setupErr != nil {
		return []string{"cannot run the case: " + got.setupErr.Error()}
	}

	problems := server.serverProblems()
	if c.Expect.MinCallMs != nil {
		// N-DURATION-MS: the duration is compared in integer milliseconds.
		ms := int(math.Round(float64(elapsed) / float64(time.Millisecond)))
		if ms < *c.Expect.MinCallMs {
			problems = append(problems, fmt.Sprintf("minCallMs: want at least %d ms, only %d ms", *c.Expect.MinCallMs, ms))
		}
	}
	wantEvents, wantRequests, checkResult, err := expectedPrefix(c)
	if err != nil {
		return append(problems, err.Error())
	}
	origin := server.origin()
	substitutedRequests, err := substitute(toAnySlice(wantRequests), origin)
	if err != nil {
		return append(problems, err.Error())
	}
	if diff := compare("requests", describeRequests(server.recorded(), wantRequests, apiKey), substitutedRequests); diff != "" {
		problems = append(problems, diff)
	}
	mu.Lock()
	observed := slices.Clone(events)
	mu.Unlock()
	if diff := compare("OnRequest / OnRetry events", describeEvents(observed, wantEvents), toAnySlice(wantEvents)); diff != "" {
		problems = append(problems, diff)
	}
	if checkResult {
		wantResult, err := substitute(c.Expect.Result, origin)
		if err != nil {
			return append(problems, err.Error())
		}
		var gotResult any
		if got.callErr != nil {
			gotResult = map[string]any{"ok": false, "error": normalizeError(got.callErr)}
		} else {
			gotResult = map[string]any{"ok": true, "value": got.value}
		}
		if diff := compare("result", gotResult, wantResult); diff != "" {
			problems = append(problems, diff)
		}
	}
	return problems
}

// ---------------------------------------------------------------------------
// Suite
// ---------------------------------------------------------------------------

func TestContract(t *testing.T) {
	contract := requireContract(t)

	var cases []*sdkCase
	var caseErrors []string
	var sdkHeads []caseHeader
	for i, raw := range contract.Cases {
		var head caseHeader
		if err := json.Unmarshal(raw, &head); err != nil {
			t.Fatalf("cases[%d]: %v", i, err)
		}
		switch head.Kind {
		case "sdk":
			sdkHeads = append(sdkHeads, head)
			c, err := decodeSdkCase(raw)
			if err != nil {
				caseErrors = append(caseErrors, fmt.Sprintf("%s: %v", head.ID, err))
				continue
			}
			cases = append(cases, c)
		case "impl":
			// For integration libraries.
		default:
			t.Errorf("cases[%d] (%s) has kind %q: this test knows only \"sdk\" and \"impl\"", i, head.ID, head.Kind)
		}
	}
	if len(sdkHeads) == 0 {
		t.Fatal(`the contract has no "sdk" case`)
	}
	for _, msg := range caseErrors {
		t.Errorf("cannot read case %s", msg)
	}

	for _, id := range contractNormalizations {
		if !slices.Contains(contract.Policy.Normalizations, id) {
			t.Errorf("normalization %s is applied here but no longer listed by the contract", id)
		}
	}
	runsCancellation := slices.Contains(contract.Policy.CancellationSdks, contractSDKName)

	// The exported constants and the config NewClient starts from are separate
	// copies of the defaults: both must match the contract.
	cfg := clientconfig.Default()
	for name, defaults := range map[string]contractDefaults{
		"the Default* constants": {
			BaseURL:      polipage.DefaultBaseURL,
			MaxRetries:   polipage.DefaultMaxRetries,
			RetryDelayMs: polipage.DefaultRetryDelay.Milliseconds(),
			TimeoutMs:    polipage.DefaultTimeout.Milliseconds(),
		},
		"the defaults of NewClient": {
			BaseURL:      cfg.BaseURL,
			MaxRetries:   cfg.MaxRetries,
			RetryDelayMs: cfg.RetryDelay.Milliseconds(),
			TimeoutMs:    cfg.Timeout.Milliseconds(),
		},
	} {
		if defaults != contract.Policy.Defaults {
			t.Errorf("%s are %+v, the contract's policy.defaults are %+v", name, defaults, contract.Policy.Defaults)
		}
	}

	var mu sync.Mutex
	passed := map[string]bool{}
	// Cleanup runs once every parallel case has returned.
	t.Cleanup(func() {
		if filtersSubtests("test.run") || filtersSubtests("test.skip") {
			t.Log("a -run or -skip filter is set: not checking that every case passed")
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if missing := unpassedCases(sdkHeads, passed, runsCancellation); len(missing) > 0 {
			t.Errorf("%d contract cases did not pass: %s", len(missing), strings.Join(missing, ", "))
		}
	})

	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			t.Parallel()
			if c.Requires == "cancellation" && !runsCancellation {
				t.Skipf("policy.cancellationSdks does not list %q", contractSDKName)
			}
			if problems := runCase(c); len(problems) > 0 {
				t.Errorf("%s\n%s", c.Title, strings.Join(problems, "\n"))
				return
			}
			mu.Lock()
			defer mu.Unlock()
			passed[c.ID] = true
		})
	}
}

// filtersSubtests reports whether the go test flag name selects subtests: only a pattern with a
// "/" can leave some cases of TestContract out.
func filtersSubtests(name string) bool {
	return strings.Contains(flag.Lookup(name).Value.String(), "/")
}

// unpassedCases returns the ids of the sdk cases that had to pass and did not. A case this file
// could not read or run is one of them; only the cancellation cases of an SDK without
// cancellation are not asked for.
func unpassedCases(heads []caseHeader, passed map[string]bool, runsCancellation bool) []string {
	var missing []string
	for _, head := range heads {
		if head.Requires == "cancellation" && !runsCancellation {
			continue
		}
		if !passed[head.ID] {
			missing = append(missing, head.ID)
		}
	}
	return missing
}

func TestContractUnpassedCases(t *testing.T) {
	t.Parallel()
	heads := []caseHeader{{ID: "a"}, {ID: "stop", Requires: "cancellation"}, {ID: "local", Requires: "localProjectCheck"}}
	for name, tc := range map[string]struct {
		passed           map[string]bool
		runsCancellation bool
		want             []string
	}{
		"all passed":                    {map[string]bool{"a": true, "stop": true, "local": true}, true, nil},
		"one not passed":                {map[string]bool{"a": true, "local": true}, true, []string{"stop"}},
		"cancellation not asked for":    {map[string]bool{"a": true, "local": true}, false, nil},
		"local project check is for go": {map[string]bool{"a": true, "stop": true}, true, []string{"local"}},
		"nothing ran":                   {nil, false, []string{"a", "local"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := unpassedCases(heads, tc.passed, tc.runsCancellation); !slices.Equal(got, tc.want) {
				t.Errorf("unpassedCases = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestContractHeaders(t *testing.T) {
	t.Parallel()
	const agent = `^poli-page-sdk-(node|go)/[0-9.]+$`
	for name, tc := range map[string]struct {
		header, value, pattern, want string
	}{
		"matches":            {"Accept", "application/json", "^application/json$", "^application/json$"},
		"this SDK's agent":   {"User-Agent", "poli-page-sdk-go/1.2.3", agent, agent},
		"not sent":           {"X-Other", "", "^a$", "not sent"},
		"does not match":     {"Accept", "text/html", "^application/json$", "sent text/html"},
		"another SDK's name": {"User-Agent", "poli-page-sdk-node/1.2.3", agent, "another SDK's: poli-page-sdk-node/1.2.3"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sent := http.Header{}
			if tc.value != "" {
				sent.Set(tc.header, tc.value)
			}
			got := describeHeaders(sent, map[string]any{tc.header: tc.pattern})
			if got[tc.header] != tc.want {
				t.Errorf("describeHeaders = %q, want %q", got[tc.header], tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Census: the public methods, params and error codes are the contract's
// ---------------------------------------------------------------------------

// censusFiles are the files of the mirror's census/ directory this SDK needs.
var censusFiles = []string{"census.py", "queries/go.scm", "requirements.txt"}

// censusTimeout bounds each Python command; pip is the slowest. It stays
// well under the 300 s the integration run gives the whole package.
const censusTimeout = time.Minute

func TestContractCensus(t *testing.T) {
	requireContract(t)
	contract, err := filepath.Abs(os.Getenv("POLI_CONTRACT"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("surface.map")
	if err != nil {
		t.Fatal(err)
	}
	var surface struct {
		Files []string `json:"files"`
	}
	if err := json.Unmarshal(raw, &surface); err != nil {
		t.Fatalf("surface.map: %v", err)
	}

	// The census reads only the files surface.map names: a method in any other would pass unseen.
	t.Run("surface.map lists every source file", func(t *testing.T) {
		all, err := filepath.Glob("*.go")
		if err != nil {
			t.Fatal(err)
		}
		sources := slices.DeleteFunc(all, func(name string) bool { return strings.HasSuffix(name, "_test.go") })
		if got := slices.Sorted(slices.Values(surface.Files)); !slices.Equal(got, sources) {
			t.Errorf("surface.map files = %v, want every non-test source file %v", got, sources)
		}
	})

	script, python := installCensus(t)
	for name, tc := range map[string]struct {
		file, added string // source appended to a copy of one file
		want        []string
	}{
		"this SDK": {},
		"a fake public method": {
			"render.go", "\nfunc (r *Render) FakeMethod() {}\n",
			[]string{"Render: extra method render.FakeMethod"},
		},
		"a fake error code": {
			"error_codes.go", "\nconst ErrCodeFake = \"FAKE_CODE\"\n",
			[]string{"codes: extra FAKE_CODE"},
		},
		"a fake client member": {
			"polipage.go", "\nfunc (c *Client) FakeMethod() {}\n",
			[]string{"Client: extra client member FakeMethod"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := "."
			if tc.file != "" {
				root = t.TempDir()
				for _, file := range append([]string{"surface.map"}, surface.Files...) {
					source, err := os.ReadFile(file)
					if err != nil {
						t.Fatal(err)
					}
					if file == tc.file {
						source = append(source, tc.added...)
					}
					writeFile(t, filepath.Join(root, file), source)
				}
			}
			if got := runCensus(t, python, script, contract, root); !slices.Equal(got, tc.want) {
				t.Errorf("census problems:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

// TestContractDocs generates the reference pages and runs the contract's docs coverage
// check on the repository: every census method has a page, an example and a line in the
// README, every API code is on the errors page, and a moved pin is in the CHANGELOG.
func TestContractDocs(t *testing.T) {
	requireContract(t)
	contract, err := filepath.Abs(os.Getenv("POLI_CONTRACT"))
	if err != nil {
		t.Fatal(err)
	}
	env := []string{"POLI_CONTRACT=" + contract}
	runWith(t, env, "go", "run", "./scripts/extract-api/main.go")

	script := filepath.Join(t.TempDir(), "check-consumer.py")
	writeFile(t, script, download(t, fmt.Sprintf(
		"https://raw.githubusercontent.com/poli-page/api-contract/%s/check-consumer.py", contractPin(t))))
	// The check compares the pin with the last release's, which a shallow clone (CI's
	// checkout) does not have.
	if strings.TrimSpace(runWith(t, nil, "git", "rev-parse", "--is-shallow-repository")) == "true" {
		env = append(env, "GIT_DIR="+fullHistory(t))
	}
	// The check reads git's output in the locale's encoding, which on Windows is not UTF-8.
	runWith(t, append(env, "PYTHONUTF8=1"), basePython(t), script, "docs")
}

// fullHistory fetches the history and tags of HEAD into a repository of its own and returns
// its git directory, so that the checkout stays as it is.
func fullHistory(t *testing.T) string {
	t.Helper()
	origin := strings.TrimSpace(runWith(t, nil, "git", "remote", "get-url", "origin"))
	head := strings.TrimSpace(runWith(t, nil, "git", "rev-parse", "HEAD"))
	dir := t.TempDir()
	runWith(t, nil, "git", "init", "--quiet", dir)
	gitDir := filepath.Join(dir, ".git")
	runWith(t, nil, "git", "--git-dir", gitDir, "fetch", "--quiet", "--tags", origin, head)
	runWith(t, nil, "git", "--git-dir", gitDir, "update-ref", "--no-deref", "HEAD", head)
	return gitDir
}

// runWith runs a command with env added to the test's own, and returns what it printed.
func runWith(t *testing.T, env []string, name string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), censusTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: the test's own commands and paths
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return string(out)
}

// installCensus downloads census/ at the commit api-contract.pin names and installs its
// grammars in a virtualenv. It returns the script and the virtualenv's Python.
func installCensus(t *testing.T) (script, python string) {
	t.Helper()
	commit := contractPin(t)
	dir := t.TempDir()
	for _, name := range censusFiles {
		url := fmt.Sprintf("https://raw.githubusercontent.com/poli-page/api-contract/%s/census/%s", commit, name)
		writeFile(t, filepath.Join(dir, name), download(t, url))
	}

	venv := filepath.Join(dir, "venv")
	runWith(t, nil, basePython(t), "-m", "venv", venv)
	python = filepath.Join(venv, "bin", "python")
	if runtime.GOOS == "windows" {
		python = filepath.Join(venv, "Scripts", "python.exe")
	}
	runWith(t, nil, python, "-m", "pip", "install", "--quiet", "--disable-pip-version-check",
		"--require-hashes", "-r", filepath.Join(dir, "requirements.txt"))
	return filepath.Join(dir, "census.py"), python
}

// contractPin is the api-contract commit api-contract.pin names.
func contractPin(t *testing.T) string {
	t.Helper()
	commit, err := contractpin.Commit(".")
	if err != nil {
		t.Fatal(err)
	}
	return commit
}

// basePython finds a Python that can make a virtualenv: Windows has no python3, and its
// Store alias of that name runs nothing.
func basePython(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"python3", "python"} {
		if exec.Command(name, "-c", "import venv").Run() == nil { //nolint:gosec // G204: one of the two names above
			return name
		}
	}
	t.Fatal("the census needs Python 3.9+ with the venv module: none found")
	return ""
}

func download(t *testing.T, url string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	body, err := contractpin.Fetch(ctx, url, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// runCensus runs census.py from the directory root and returns the problems it printed.
func runCensus(t *testing.T, python, script, contract, root string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), censusTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, script) //nolint:gosec // G204: the test's own Python and paths
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "POLI_CONTRACT="+contract)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	problems := strings.FieldsFunc(string(out), func(r rune) bool { return r == '\n' || r == '\r' })
	// Exit 1 with problems on stdout is a verdict; anything else (a usage error, a missing
	// grammar, another contract format, a crash) is not.
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1 || len(problems) == 0) {
		t.Fatalf("census: %v\n%s", err, stderr.String())
	}
	return problems
}
