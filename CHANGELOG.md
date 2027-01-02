# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- `ThumbnailOptions.ShortSide`: the short side of each page in pixels, whatever
  its orientation. `Width` is its deprecated name; the API refuses both
  together.
- `Render.Preview(ctx, in)` returns the paginated HTML and page count of a
  render input (`PreviewResult`), on `POST /v1/preview`. Nothing is stored or
  billed.
- `Auth.Whoami(ctx)` says who the API key is, in which organization and
  environment (`Identity`, `IdentityAuth`, `IdentityKey`, `IdentityOrg`,
  `IdentityServiceAccount`), on `GET /v1/me`.
- `DocumentDescriptor.DeleteAfter` (`*string`, ISO 8601): when the API deletes
  the document, nil when it is kept until deleted or the API predates 0.26.
- `DocumentDescriptor.Storage` (`string`): `"ephemeral"`, `"permanent"`, or
  any value a newer API adds, returned as is; empty when the API predates
  0.26. The SDK never compares `DeleteAfter` with its own clock: a deleted
  document is the API's `410 DOCUMENT_GONE`.
- `DocumentDescriptor.Diagnostics` (`[]Diagnostic`): what the render did
  silently. Each `Diagnostic` has a `Kind` (`"clipped"`, `"missing-asset"`,
  `"dropped-font"`, `"missing-character"`, `"ignored-attribute"`,
  `"ignored-style"`, or any value a newer API adds, returned as is), a
  `Message`, and an `ElementID` or a `Path` when the API sends one. Nil when
  the response has no `diagnostics`.
- `ErrCodeOrganizationDeletionScheduled` and `ErrCodeAccountDeletionScheduled`
  (401), `ErrCodeEnvironmentNotFound` (404), `ErrCodeStorageError` and
  `ErrCodeTemplateHTMLMissing` (500, retried).
- `ErrCodeUnsupportedFeature` (422 `UNSUPPORTED_FEATURE`, not retried): the
  document uses something the renderer does not support, named in `Message`.
- `option.RenderOption`, the type of the render methods' options. It is an
  alias of `option.RequestOption`, so existing calls compile unchanged.

### Removed

- The `ErrCodeUnknownError` constant: no contract list holds `unknown_error`.
  The SDK still sets that code on an error body with neither `code` nor
  `error`; compare with the string `"unknown_error"`.

### Changed

- CI, the integration tests and the Release workflow run the API contract
  v0.33.0-dev.3 (pinned in `api-contract.pin`, contract format 6). Every case
  must pass: `tests/contract-skip.json` is gone, and the contract test fails,
  instead of skipping, when `POLI_CONTRACT` is not set. The publish upload
  routes and error codes of the API are not exposed by this SDK.
- The tests also run the contract's census, which fails on a missing or extra
  public method, param or error code.
- The `ErrCode*` constants are declared in `error_codes.go`.
- The reference pages take the method, param and code names from the census:
  there are now pages for `Render.Preview` and `Auth.Whoami`, the errors page
  lists every API code by HTTP status, the types page lists the `option`
  constructors, and the tests run the contract's docs coverage check.
- A commit of `main` reports the version it will be released as: the
  `User-Agent` of this one says `0.33.0`.
- `scripts/release.sh` and the Release workflow also refuse a release that
  removes a public symbol of the last one without a major bump (before 1.0, a
  minor bump).

### Fixed

- The docs and comments say that `sandbox` documents expire at most 7 days after
  creation, not 30 days.

## [0.19.0] - 2026-12-05

### Added

- `DocumentDescriptor.SHA256` (`*string`): the SHA-256 of the PDF, nil when the
  API recorded none or predates 0.19.
- `Documents.Proof(ctx, id)` returns the integrity proof of a stored document
  and its signed JWS (`DocumentProofResult`, `DocumentProof`,
  `DocumentProofDocument`, `DocumentProofHashes`). Open values (`State`,
  `Type`, `Version`) come back as the API sent them. The SDK does not verify
  the JWS.
- `Documents.Verify(ctx, sha256)`, `Documents.VerifyBytes(ctx, data)` and
  `Documents.VerifyFile(ctx, path)` return the documents whose PDF has a given
  SHA-256 (`VerifyResult`, `IntegrityMatch`; `Matches` is never nil). The two
  helpers hash locally and never upload the PDF; `VerifyFile` streams the file.
  A file that cannot be read, or is not a regular file, returns `io_error`
  (`Failed to read file: <path>: <reason>`) and sends no request.
- `PROOF_NOT_AVAILABLE` (404, not retried) and `PROOF_SIGNING_UNAVAILABLE`
  (503, retried) error codes, as `ErrCodeProofNotAvailable`,
  `ErrCodeProofSigningUnavailable` and the sentinels `ErrProofNotAvailable`,
  `ErrProofSigningUnavailable`.

### Changed

- CI and the integration tests run the API contract v0.19.0.

## [0.18.0] - 2026-12-04

### Added

- `PROJECT_ROLE_REQUIRED` (403, not retried) and `PROJECT_ACCESS_REQUIRES_PRO`
  (403, not retried) error codes, as `ErrCodeProjectRoleRequired` and
  `ErrCodeProjectAccessRequiresPro`. `errors.Is(err, ErrForbidden)` matches
  both. Role required: your role on this restricted project is too low (the
  body names `requiredRole`), so ask a maintainer of the project, or an owner
  or admin, for it. Access requires Pro: project-level access needs the Pro
  plan or above.

### Changed

- CI, the integration tests and the Release workflow run the API contract
  v0.18.0.

## [0.17.0] - 2026-12-01

### Added

- `API_KEY_EXPIRED` (401, not retried) and `PROJECT_OUT_OF_SCOPE` (403, not
  retried) error codes, as `ErrCodeAPIKeyExpired` and
  `ErrCodeProjectOutOfScope`. `errors.Is(err, ErrUnauthorized)` now also
  matches `API_KEY_EXPIRED`, and `errors.Is(err, ErrForbidden)` also matches
  `PROJECT_OUT_OF_SCOPE`. Expired key: create a new key in the dashboard and
  update `POLI_PAGE_API_KEY`. Out of scope: use a key that includes the
  project.

### Changed

- CI runs the API contract v0.17.0. `INVALID_API_KEY` now also covers a
  revoked key, a deleted environment and a disabled or deleted service
  account.

## [0.15.0] - 2026-11-17

Conformance with the Poli Page API contract v0.15.0
([poli-page/api-contract](https://github.com/poli-page/api-contract)). The
SDK shares its major.minor with the Poli Page API, so it moves from 0.13 to
0.15 (see [RELEASING.md](RELEASING.md#versions)). No API change: upgrading
needs no code change.

### Added

- Docs: the README, the errors page and the error lists of `Render.PDF`,
  `Render.PDFStream`, `Render.Document` and `RenderToFile` name
  `TEMPLATE_UNSAFE` (400): the template, a partial or an SVG asset holds
  script or another injection attempt. Not retried: fix the template.

### Changed

- CI runs the API contract v0.15.0 (format 2): the harness fails a call that
  returns sooner than the case's `expect.minCallMs`, which the `timeout.hang`
  and `download.timeout` cases now use instead of a per-request
  `minGapMsBefore`. The contract adds the retry rule R-WAIT-FULL: no wait (a
  timeout or a retry delay) ends early. Go's timers and context deadlines
  never fire early, so the SDK already met it unchanged.
- `internal/version.Version`, sent in the `User-Agent`, is `0.15.0`.

## [0.13.0] - 2026-11-02

Conformance with the Poli Page API contract v0.13.0
([poli-page/api-contract](https://github.com/poli-page/api-contract)). The
SDK now shares its major.minor with the Poli Page API, so it moves from 0.11
to 0.13 (see [RELEASING.md](RELEASING.md#versions)). The module path stays
`github.com/poli-page/sdk-go`. See
[MIGRATION.md](MIGRATION.md#from-0110-to-0130).

### Added

- `invalid_response`: a 2xx answer whose body is not JSON, from a method that
  expects JSON (`Render.Document`, the render call of `Render.PDF` and
  `Render.PDFStream`, `Documents.Get`, `Documents.Thumbnails`), returns
  `*Error` with `Code == ErrCodeInvalidResponse`, the message
  `Invalid response: HTTP <status> body is not JSON`, the real 2xx as
  `StatusCode`, the answer's `x-request-id` as `RequestID` and the
  `*json.SyntaxError` as `Cause`. It is never retried, `IsRetryable()` is
  `false`, and `OnError` fires with it. Such a body usually comes from a
  proxy or a captive portal between your server and the API. New sentinel
  `ErrInvalidResponse`.
- `ToPayload()` answers `Status` 502 for `invalid_response`. The error's own
  `StatusCode` keeps the real 2xx.
- `scripts/release.sh` and a new Release workflow, run on a pushed `v*` tag,
  check that the API contract pinned for the tests has the release's
  major.minor (`scripts/check-contract-version.sh`). The workflow also checks
  `internal/version.Version` and the CHANGELOG section against the tag.
- `RELEASING.md`, with how SDK versions follow the API's.

### Changed

- **Breaking:** a 2xx whose body is not JSON was `INTERNAL_ERROR`
  (`failed to decode response body: …`); it is now `invalid_response`
  (above). Valid JSON of an unexpected shape is still `INTERNAL_ERROR`.
- **Breaking:** `RenderToFile` failures to write the file were `io_failed`
  (`ErrCodeIOFailed`, `ErrIOFailed`) with messages of their own; they are now
  `io_error` (`ErrCodeIOError`, `ErrIOError`): no status, the message
  `Failed to write PDF: <path>: <reason>` with the path the caller passed
  (never the temporary file) and the `os` error's own text, for example
  `Failed to write PDF: /out/invoice.pdf: permission denied`, that error as
  `Cause`, never retried.
- `RenderToFile` writes to a temporary file in the target's directory and
  renames it over the target only once the PDF is complete. When anything
  fails (the render, the download or the write), the target is left as it
  was: an existing file keeps its content and a missing one is not created.
  The directory and the temporary file are prepared before the render, so a
  path that cannot be written costs no render.
- `RenderToFile` follows a symbolic link (or a chain of them) to the file it
  names and writes that file, so the link stays a link. An existing target
  keeps its permission bits, without setuid, setgid or sticky; its owner and
  group are not kept, and other hard
  links to it keep the old content, since the PDF is a new file renamed into
  place.
- `RenderToFile` refuses an existing target that is not
  writable (a read-only file) with `io_error`, before any API call. Before,
  it failed on opening the file after the render.
- **Breaking:** `RenderToFile` refuses an existing target that is not a
  regular file (a directory, FIFO, socket or device such as `/dev/stdout`)
  with `io_error` and the reason `not a regular file`, before any API call.
  To write the PDF to a pipe or to stdout, copy `Render.PDFStream` into it.
- A zero or negative `option.WithTimeout` / `option.WithRequestTimeout` sets
  no SDK bound on an API attempt, as for the download: only the caller's
  context bounds it. Before, every attempt timed out at once.
- The presigned-URL download is bounded by the client's timeout
  (`option.WithTimeout`, or the call's `option.WithRequestTimeout`), on top
  of the caller's context: when the context has its own deadline, the first
  bound to end wins. Before, `Render.PDF`,
  `Render.PDFStream` and `RenderToFile` downloads had no SDK bound, and
  `DownloadPDF` had one only with `option.WithDownloadTimeout`. For
  `Render.PDF` and `DownloadPDF` the timeout bounds the whole download. For
  `Render.PDFStream` and `RenderToFile` it is an idle timeout: the wait for
  the storage's answer and for each read, so a large PDF read at the
  caller's pace is not cut off. `option.WithDownloadTimeout(d)` still
  overrides it for one `DownloadPDF` call, and `0` removes the bound.
- A download that outlasts its timeout returns `DOWNLOAD_FAILED` with the
  message `Failed to download PDF: timeout` (was
  `Failed to download PDF: network error`). No status, not retryable. Only
  the SDK's own timer gives this message: the caller's own deadline, or the
  `Timeout` of an `*http.Client` passed with `option.WithHTTPClient`, still
  gives `network error`.
- Each API attempt's timeout (`option.WithTimeout`, `option.WithRequestTimeout`)
  now applies on top of the caller's context deadline, and the first to end
  wins. Before, a context with a deadline replaced the SDK's timeout, so a
  long job deadline let one stalled attempt use all of it. The SDK's timeout
  gives `Request timed out after <ms>ms` and is retried; the caller's own
  deadline is still `timeout`, never retried.
- `User-Agent` is `poli-page-sdk-go/0.13.0`.
- CI runs the API contract v0.13.0.

## [0.11.0] - 2026-10-30

Environments replace versions: an API key (`pp_{env}_…`) carries its
environment and a render uses the project's copy published there. Breaking,
with no deprecation window.

Conformance with the Poli Page API contract v1.3.0
([poli-page/api-contract](https://github.com/poli-page/api-contract)). See
[MIGRATION.md](MIGRATION.md#from-09x-to-0110).

### Removed

- `Render.Preview`, `PreviewResult`, `InlineModeInput` and the sealed
  `RenderInput` interface: the API removed `POST /v1/render/preview` and
  inline-HTML rendering. `Documents.Preview` stays.
- The `Version` field of the render input and of `DocumentDescriptor`.
- The `Opt` helper (its only use was `Version`).
- The `Environment` type and its `EnvironmentSandbox` / `EnvironmentLive`
  constants.
- Error codes `VERSION_NOT_FOUND`, `INVALID_VERSION_FORMAT`,
  `VERSION_REQUIRED`, `INVALID_VERSION_FOR_KEY_ENV`,
  `MISSING_PROJECT_OR_TEMPLATE`, `GONE` and `PAYMENT_REQUIRED`, and the
  `ErrVersionNotFound`, `ErrGone` and `ErrPaymentRequired` sentinels.

### Changed

- `ProjectModeInput` is renamed `RenderInput` (a struct) and is the only
  render input. The request body holds only `project`, `template`, `data`,
  `metadata`, `format`, `orientation` and `locale`; unset optional fields
  are omitted.
- `DocumentDescriptor.Environment` is a plain `string` holding any
  environment name the API returns (`sandbox`, `live`, `staging`, …).
- `ThumbnailOptions` fields are all optional: an unset option is not sent
  and a zero `ThumbnailOptions` sends `{}` (API defaults: 400 px wide
  JPEG). The SDK does not check bounds.
- `Documents.Delete` documents that a re-delete succeeds (the API answers
  `204`).
- **Breaking:** `DOWNLOAD_FAILED` is never retryable, whatever the storage status
  (was retryable for a storage 5xx or 429). Contract v1.3.0.
- **Breaking:** `QUOTA_EXCEEDED` and `OVERAGE_CAP_EXCEEDED` (429) and
  `STORAGE_ACCESS_DENIED` (502) are no longer retried, even with a
  `Retry-After` header, and `(*Error).IsRetryable()` now returns `false` for
  them (it returned `true` for any 429 or 5xx). They last until the monthly
  reset or until the bucket access is restored, so the SDK used to wait up to
  30 s per retry for nothing. `RATE_LIMIT_EXCEEDED` and every other 429 and
  5xx are still retried. Code that requeues on `IsRetryable()` stops
  requeueing these three.
- **Breaking:** `Retry-After: 0` retries at once. It used to be treated as no
  header, so the backoff applied.
- `Retry-After` is read as integer seconds or an HTTP-date only. Any other
  value (`1.5`, `-1`, `soon`) falls back to the backoff instead of being
  parsed as a float; an integer too large for any integer type clamps to the
  30 s cap (it could wrap to a zero or negative delay). `Retry-After-Ms` is
  ignored, as before.
- SDK error messages are the exact texts of the SDK specification:
  - `invalid_options` for a missing or empty API key: `apiKey is required`
    (was `option.WithAPIKey is required`).
  - `network_error`: `Network request failed` (was the `net/http` error
    text); the `net/http` error is still the `Cause`.
  - `timeout`: `Request timed out after <ms>ms`, the attempt's timeout in
    whole milliseconds (was `request timed out after <duration>`, e.g. `1m0s`).
  - `aborted`: `Request was aborted` (was `request was aborted`).
  - `DOWNLOAD_FAILED`: `Failed to download PDF: HTTP <status>` (was
    `failed to download PDF: <status> <status text>`), and
    `Failed to download PDF: network error` when the download gets no answer
    (was the `net/http` error text, now the `Cause`).
  - A non-JSON error body: `HTTP <status>` (was
    `HTTP <status>: response body was not valid JSON`); the code is still
    `INTERNAL_ERROR` with the real status.
  - `PROJECT_REQUIRED_FOR_DOCUMENT` raised before any request:
    `project is required` (was
    `Render.Document/PDF/PDFStream require RenderInput.Project`).
- Canceling the context during the PDF download of `Render.PDF`,
  `Render.PDFStream` or `DownloadPDF` returns `aborted` instead of
  `DOWNLOAD_FAILED`, whether it happens before the storage answers or while
  the body is read.
- A 2xx API answer is read in full inside its attempt. A body cut off
  mid-read is `network_error` (`Network request failed`, the read error as
  `Cause`), and a body that outlasts the attempt's timeout is `timeout`. Both
  were `INTERNAL_ERROR` with status 200, which is not retryable; now they are
  retried like any network failure or timeout (a retried render can then
  store a second document, as with any retry after the request reached the
  API). Canceling the context while the answer is read returns `aborted`.
  `OnResponse` now fires once the body is read.
- **Breaking:** `json.Marshal` of a `Payload` (from `(*Error).ToPayload()`)
  writes `"status": null` and `"requestId": null` when they are unknown, as
  the SDK specification says; both keys used to be omitted. The Go fields
  keep their types (`Status int`, `RequestID string`, zero when unknown).
  JSON consumers that test for a missing key must test for `null`.
- An error body whose `code`, `error`, `detail`, `title` or `message` is not
  a string ignores that field instead of being read as a non-JSON body; JSON
  that is not an object gives `unknown_error` and `HTTP <status>`.

### Fixed

- A non-2xx answer whose body fails while it is read no longer takes its code
  and message from the bytes received so far, nor hides the read error. A
  context canceled during that read returns `aborted` at once, whatever the
  status (a caller deadline returns `timeout` at once): before, a 4xx gave the
  partial body's code (or `INTERNAL_ERROR`), and a 5xx or 429 could fire
  `OnRetry` before returning `aborted`. Any other read
  failure is handled as a non-JSON error body: `INTERNAL_ERROR`,
  `HTTP <status>`, the real status and request id (so a 5xx or 429 is still
  retried), and the read error as `Cause`. That includes the attempt timeout
  firing mid-body.
- A failure while the PDF body is read no longer escapes as a raw `net/http`
  error: `Render.PDF`, `DownloadPDF` and reads of the `Render.PDFStream`
  stream return an `*Error`, `aborted` when the context is canceled mid-body
  and `DOWNLOAD_FAILED` with `Failed to download PDF: network error` when the
  connection drops mid-body. The read error is the `Cause`, so `errors.Is`
  (for example with `io.ErrUnexpectedEOF` or `context.Canceled`) and
  `errors.Unwrap` reach it.
- A POST (`Render.*`, `Documents.Thumbnails`) is never resent behind the
  SDK's back. `net/http`'s Transport resent it once when a reused keep-alive
  connection died before any answer, because it carries `Idempotency-Key`:
  `OnRequest` did not see that attempt, `WithMaxRetries` did not count it, and
  as the API does not deduplicate, a render could be stored twice. The failure
  now surfaces as `network_error` and goes through the SDK's own retry.
  The transport may still resend a GET once on a stale keep-alive connection,
  which stores nothing.
  The cost: over HTTP/2, `net/http` also used to resend a POST that the server
  refused before processing it (a refused stream or a `GOAWAY`). That case now
  comes back as `network_error` too and goes through the SDK's own retry, one
  backoff later; with `WithMaxRetries(0)` it reaches the caller. Such an
  attempt was never processed, so retrying it cannot duplicate a render.
- Docs: the retries page and the README no longer claim the API
  deduplicates on `Idempotency-Key`. It does not: the key is stable across the
  retries of one call, and a render retried after a late 5xx, a `timeout` or a
  `network_error` can store a second document.

### Added

- `ThumbnailFormatWebP`.
- `ErrDocumentGone` sentinel (`410 DOCUMENT_GONE`).
- Error codes `PUBLISH_IN_PROGRESS`, `ENVIRONMENT_MISMATCH`,
  `PROJECT_NOT_IN_ENVIRONMENT`, `TEMPLATE_NOT_FOUND`, `DOCUMENT_GONE`,
  `ENVIRONMENT_PROTECTED`, `ORGANIZATION_PAYMENT_GRACE`, `EMPTY_DOCUMENT`,
  `STORAGE_ACCESS_DENIED`, `ORGANIZATION_MIGRATING`, `PROJECT_NOT_FOUND`,
  `TEMPLATE_ERROR`, `THUMBNAILS_NOT_AVAILABLE`, `RATE_LIMIT_EXCEEDED`,
  `RENDER_BODY_TOO_LARGE`, `DOCUMENT_TOO_LARGE` and `RENDER_TIMEOUT`.
  `503 PUBLISH_IN_PROGRESS` is retried like any 5xx, honouring
  `Retry-After`.
- Known error code `TEMPLATE_UNSAFE` (400): the template, a partial or an SVG asset
  holds an injection attempt; `detail` names it. Not retried.
- `contract_test.go` runs every SDK case of the API contract against a local
  mock server; CI pins the contract by commit (`poli-page/api-contract`
  action) and Dependabot proposes each new version. Run it locally with
  `POLI_CONTRACT=<path to contract.json> go test ./...`.

### Documentation and demo

- README and docs site: the quick start renders `getting-started`/`welcome`
  with a `sandbox` key and no version. "Authentication & environments"
  has the key format, its regex, the environment table and the `sandbox`
  properties (watermarked, not counted, 30-day expiry). Template previews
  and inline HTML point to the playground, https://play.poli.page.
- `cmd/demo` asks for a `sandbox` key and checks a pasted key's format
  only. Its last step, `not-found`, renders template `does-not-exist`,
  expects `404 TEMPLATE_NOT_FOUND` and prints the error's code, status,
  message and request id; any other result fails the demo.
- The docs reference lists the new error codes per method.
- `MIGRATION.md` has a "From 0.9.x to 0.11.0" entry.

## [0.9.0-rc.1] - 2026-05-21

Release candidate for `v1.0.0`. Behaviour-identical to
`@poli-page/sdk@1.0` (see [MIGRATION.md](MIGRATION.md#10) for the parity
checklist).

### Added

- `polipage.Client` constructed via `polipage.NewClient(opts ...option.RequestOption)`.
- Functional options in the `option` subpackage:
  `WithAPIKey`, `WithBaseURL`, `WithMaxRetries`, `WithRetryDelay`,
  `WithTimeout`, `WithHTTPClient`, `WithLogger`, `WithOnRetry`,
  `WithOnError`, `WithIdempotencyKey` (per-call).
- Render namespace: `Render.PDF`, `Render.PDFStream`, `Render.Preview`,
  `Render.Document`.
- Documents namespace: `Documents.Get`, `Documents.Preview`,
  `Documents.Thumbnails`, `Documents.Delete`.
- `DocumentDescriptor.DownloadPDF(ctx)` method using the parent
  client's `*http.Client` (no auth, no retry).
- `polipage.RenderToFile(ctx, client, input, path)` free function — streams
  the PDF to disk via `Render.PDFStream` + `io.Copy`.
- Sealed `RenderInput` marker interface satisfied by `ProjectModeInput`
  and `InlineModeInput` only — `Render.PDF/PDFStream/Document` enforce
  project-mode-only at compile time.
- `Opt[T any](v T) *T` generic helper for setting optional pointer-typed
  fields with literal values.
- Typed error `*polipage.Error` with `Code`, `StatusCode`, `Message`,
  `RequestID`, `Cause`; implements `errors.Unwrap` and a custom
  `errors.Is` matcher.
- Sentinel errors: `ErrUnauthorized`, `ErrForbidden`, `ErrNotFound`,
  `ErrVersionNotFound`, `ErrDocumentNotFound`, `ErrGone`, `ErrValidation`,
  `ErrRateLimit`, `ErrTimeout`, `ErrAborted`, `ErrNetwork`,
  `ErrDownloadFailed`.
- Predicate helpers: `IsAuthError` (401 + 403), `IsRateLimitError`,
  `IsValidationError`, `IsNetworkError`, `IsRetryable`.
- Retry loop: exponential backoff with jitter `[0.5, 1.5)`,
  `Retry-After` honoured up to 30s, cancellable mid-flight via
  `context.Context.Done()`.
- `log/slog` integration via `option.WithLogger` — DEBUG/attempt,
  WARN/retry, ERROR/terminal. API keys and credentials never logged.
- Cancellation + per-call timeout via `context.Context`.
- Runnable demo at `cmd/demo` exercising every public method against
  the real API. First-run prompts for `pp_test_*` key and persists to
  `.env`; subsequent runs are silent.

### Build & supply chain

- Zero runtime dependencies — Go standard library only.
- Go 1.25 floor (CI matrix: 1.25 + 1.26 on Linux, 1.26 on macOS +
  Windows).
- golangci-lint v2 config with `bodyclose`, `errcheck`, `gocritic`,
  `gosec` (G301/G304/G306 excluded for SDK file helpers), `govet`,
  `ineffassign`, `nilerr`, `revive` (exported-doc-comments enforced),
  `staticcheck`, `unused`, plus `gofmt` and `goimports` formatters.
