// Package option holds the functional options for constructing a
// polipage.Client and overriding behavior on individual method calls.
//
// Construction-only options (WithAPIKey, WithMaxRetries, WithLogger, ...)
// are passed to polipage.NewClient. Per-call options (WithIdempotencyKey)
// are passed as the variadic last argument on any method that accepts
// option.RequestOption.
package option

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/poli-page/sdk-go/internal/clientconfig"
)

// RequestOption configures the client at NewClient, or one call when passed to
// a method. Options apply in order; later options override earlier ones for the
// same field.
type RequestOption func(*clientconfig.Config) error

// RenderOption is the per-call option of the render methods, which take
// [WithIdempotencyKey] and the per-call options every method takes.
// It is an alias of [RequestOption]: the two are the same type.
type RenderOption = RequestOption

// RetryEvent is re-exported from the underlying [clientconfig.RetryEvent]
// so users importing only the option package can spell the hook signature
// without reaching for polipage.RetryEvent.
type RetryEvent = clientconfig.RetryEvent

// RequestEvent is re-exported from the underlying [clientconfig.RequestEvent]
// so callers importing only the option package can spell the hook signature
// without reaching for polipage.RequestEvent.
type RequestEvent = clientconfig.RequestEvent

// ResponseEvent is re-exported from the underlying [clientconfig.ResponseEvent].
type ResponseEvent = clientconfig.ResponseEvent

// WithAPIKey sets the Poli Page API key used in the Authorization header.
// Required — NewClient surfaces an *Error with Code == "invalid_options"
// on the first method call if no key was supplied.
func WithAPIKey(key string) RequestOption {
	return func(c *clientconfig.Config) error {
		c.APIKey = key
		return nil
	}
}

// WithBaseURL overrides the API base URL.
func WithBaseURL(url string) RequestOption {
	return func(c *clientconfig.Config) error {
		c.BaseURL = url
		return nil
	}
}

// WithMaxRetries sets the retry budget on top of the initial attempt.
// 0 disables retries (single attempt). Default 2 (3 attempts total).
func WithMaxRetries(n int) RequestOption {
	return func(c *clientconfig.Config) error {
		c.MaxRetries = n
		return nil
	}
}

// WithRetryDelay sets the base exponential-backoff delay. The first retry
// waits ~d × jitter, the second ~2d × jitter, etc. Default 500ms.
func WithRetryDelay(d time.Duration) RequestOption {
	return func(c *clientconfig.Config) error {
		c.RetryDelay = d
		return nil
	}
}

// WithTimeout sets the timeout of each API attempt. Default 60s. It applies
// on top of the caller's context: when the context has its own deadline, the
// first to end wins. Only this timeout gives the timeout error's message
// "Request timed out after <ms>ms"; the caller's own deadline is a timeout
// too, but is never retried. A zero or negative d sets no SDK bound: only
// the caller's context bounds the attempts and the download.
//
// The same value bounds the presigned PDF download: the whole download for
// Render.PDF and DownloadPDF, an idle timeout (the wait for the storage's
// answer and for each read) for Render.PDFStream and RenderToFile. The
// download bound applies on top of the caller's context: the first bound to
// end wins.
func WithTimeout(d time.Duration) RequestOption {
	return func(c *clientconfig.Config) error {
		c.Timeout = d
		return nil
	}
}

// WithHTTPClient injects a custom *http.Client. The SDK uses it as-is and
// does not touch its Timeout field — the SDK's WithTimeout becomes a
// context.WithTimeout default instead.
func WithHTTPClient(client *http.Client) RequestOption {
	return func(c *clientconfig.Config) error {
		c.HTTPClient = client
		return nil
	}
}

// WithLogger sets a structured logger that receives one DEBUG line per
// HTTP attempt, one WARN per retry, and one ERROR per terminal failure.
// Default is slog.New(slog.DiscardHandler{}) — silent.
func WithLogger(l *slog.Logger) RequestOption {
	return func(c *clientconfig.Config) error {
		c.Logger = l
		return nil
	}
}

// WithOnRetry registers a hook that fires before each retry sleep, with
// the attempt number, delay, and the error that triggered the retry.
// Panics inside the hook are recovered — hooks never break the request.
func WithOnRetry(fn func(RetryEvent)) RequestOption {
	return func(c *clientconfig.Config) error {
		c.OnRetry = fn
		return nil
	}
}

// WithOnError registers a hook that fires once at terminal failure (retries
// exhausted, non-retryable error, or aborted). The argument is the *Error
// returned to the caller — use errors.As to extract typed fields.
// Panics inside the hook are recovered.
func WithOnError(fn func(error)) RequestOption {
	return func(c *clientconfig.Config) error {
		c.OnError = fn
		return nil
	}
}

// WithOnRequest registers a hook that fires before each HTTP attempt with
// the method, absolute URL, and 1-based attempt number. Useful for
// distributed tracing or per-attempt logging. Panics inside the hook are
// recovered — hooks never break the request.
func WithOnRequest(fn func(RequestEvent)) RequestOption {
	return func(c *clientconfig.Config) error {
		c.OnRequest = fn
		return nil
	}
}

// WithOnResponse registers a hook that fires once per successful (2xx)
// attempt, after the answer's body has been read in full, with the status,
// the x-request-id header value (empty when absent), and the duration in
// milliseconds from just before the request was sent until the body was
// read. It never fires for a 2xx whose body read fails (a dropped
// connection, a timeout or a cancellation mid-body): that attempt surfaces
// via OnRetry or OnError like any failure. Non-2xx outcomes surface via
// OnRetry (retryable) or OnError (terminal) instead. Panics inside the hook
// are recovered.
func WithOnResponse(fn func(ResponseEvent)) RequestOption {
	return func(c *clientconfig.Config) error {
		c.OnResponse = fn
		return nil
	}
}

// WithIdempotencyKey overrides the auto-generated UUID4 Idempotency-Key
// header on a POST request. Pass this as the last argument to a render or
// thumbnails call when the caller has a natural idempotency identifier
// (e.g. an invoice number).
func WithIdempotencyKey(key string) RequestOption {
	return func(c *clientconfig.Config) error {
		c.IdempotencyKey = key
		return nil
	}
}

// WithRequestTimeout overrides the per-request deadline for a single call.
// Pass as the last argument to any method to override the client-wide
// [WithTimeout] for that call only, the PDF download of Render.PDF and
// Render.PDFStream included. It applies on top of the caller's context: when
// the context has its own deadline, the first to end wins.
//
// Setting WithRequestTimeout at construction time also adjusts the client
// default, identically to [WithTimeout].
func WithRequestTimeout(d time.Duration) RequestOption {
	return func(c *clientconfig.Config) error {
		c.Timeout = d
		return nil
	}
}

// WithHeader attaches an extra HTTP header to outgoing requests. Pass at
// construction time to add the header to every request, or as a per-call
// last argument to override / add per-request. Per-call entries override
// construction-time entries for the same key.
//
// Useful for tracing IDs, custom auth proxy tokens, or feature flags. The
// SDK's own headers (Authorization, Content-Type, Accept, User-Agent,
// Idempotency-Key) are written first; if a caller-supplied key matches one
// of these, the caller wins — use with care.
func WithHeader(key, value string) RequestOption {
	return func(c *clientconfig.Config) error {
		if c.Headers == nil {
			c.Headers = make(map[string]string, 1)
		}
		c.Headers[key] = value
		return nil
	}
}

// DownloadOption configures a presigned-URL download. Distinct from
// RequestOption because the presigned fetch is not subject to retries,
// idempotency, or the SDK's auth header — only narrow knobs apply.
type DownloadOption func(*DownloadConfig)

// DownloadConfig is the resolved per-call config for
// (*DocumentDescriptor).DownloadPDF. Exposed in the option package so
// future options compose cleanly.
type DownloadConfig struct {
	// Timeout bounds the whole download, on top of the caller's context.
	// It starts as the client's [WithTimeout]; zero or negative means no
	// SDK-imposed timeout (the caller's context as-is).
	Timeout time.Duration
}

// WithDownloadTimeout sets the deadline of one DownloadPDF call, in place of
// the client's [WithTimeout], which bounds it otherwise. Useful when the
// caller wants to bound an S3 fetch independently of the API-call timeout;
// 0 removes the SDK-imposed bound. It applies on top of the caller's ctx:
// when ctx has a deadline or is canceled, the first bound to end wins.
func WithDownloadTimeout(d time.Duration) DownloadOption {
	return func(c *DownloadConfig) {
		c.Timeout = d
	}
}
