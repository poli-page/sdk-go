package polipage

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Error is the single error type raised by the SDK: API errors, network
// failures, timeouts, caller cancellation, download failures, invalid
// responses, file write failures and constructor validation failures all
// surface as *Error.
//
// Callers can use either errors.Is against the package-level sentinels
// (ErrNotFound, ErrUnauthorized, etc.) for quick branching or errors.As
// to inspect Code, StatusCode, RequestID, and the wrapped Cause.
type Error struct {
	// Code is the machine-readable error code. For HTTP errors this is the
	// API's code field (verbatim); for SDK-internal errors it is one of
	// ErrCode* (invalid_options, network_error, timeout, aborted, etc.).
	Code string
	// StatusCode is the HTTP response status. Zero for SDK-internal errors
	// (network failure, timeout, abort, constructor validation).
	StatusCode int
	// Message is the human-readable error message.
	Message string
	// RequestID is the x-request-id header value when present; empty otherwise.
	RequestID string
	// Cause is the underlying error this *Error wraps. nil when the error
	// originated in the SDK itself with no upstream cause.
	Cause error
}

// Error implements the error interface. The format is stable but not parseable
// — callers wanting structured access should use errors.As to extract *Error.
func (e *Error) Error() string {
	if e.StatusCode == 0 {
		return fmt.Sprintf("polipage: %s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("polipage: %s [%d]: %s", e.Code, e.StatusCode, e.Message)
}

// Unwrap exposes the wrapped Cause to errors.Is and errors.As.
func (e *Error) Unwrap() error { return e.Cause }

// Payload is the canonical wire shape for framework integrations:
// {code, message, status, requestId}, exactly these four JSON keys. Status is
// the API HTTP status for status-bearing failures, 503 for network failures,
// 504 for timeouts, 502 for invalid_response (whose own StatusCode is the
// real 2xx, which an integration must not answer an error with), and 0
// otherwise. In JSON, a zero Status and an empty RequestID are null.
//
// Do not embed Payload in another struct: its MarshalJSON is promoted, so
// the embedding struct marshals as the Payload alone and its own fields
// drop out of the JSON. Use a named field instead.
type Payload struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Status    int    `json:"status"`
	RequestID string `json:"requestId"`
}

// MarshalJSON writes Status and RequestID as null when they are unknown
// (zero and empty), as the SDK specification's toPayload() does.
func (p Payload) MarshalJSON() ([]byte, error) {
	var status *int
	if p.Status != 0 {
		status = &p.Status
	}
	var requestID *string
	if p.RequestID != "" {
		requestID = &p.RequestID
	}
	return json.Marshal(struct {
		Code      string  `json:"code"`
		Message   string  `json:"message"`
		Status    *int    `json:"status"`
		RequestID *string `json:"requestId"`
	}{p.Code, p.Message, status, requestID})
}

// ToPayload returns the canonical wire payload for framework integrations.
// The Error.StatusCode field is never changed: it stays 0 for transport
// failures and keeps the real 2xx for invalid_response. Only the payload
// surfaces 503, 504 and 502, so callers reading StatusCode are not affected.
func (e *Error) ToPayload() Payload {
	status := e.StatusCode
	switch {
	case e.Code == ErrCodeInvalidResponse:
		status = 502
	case status == 0 && e.Code == ErrCodeTimeout:
		status = 504
	case status == 0 && e.Code == ErrCodeNetworkError:
		status = 503
	}
	return Payload{
		Code:      e.Code,
		Message:   e.Message,
		Status:    status,
		RequestID: e.RequestID,
	}
}

// Is supports errors.Is by matching the receiver against package-level
// sentinel errors via their Code field. A small number of logical groups
// (auth: MISSING_API_KEY / INVALID_API_KEY / API_KEY_EXPIRED; forbidden:
// FORBIDDEN / PROJECT_OUT_OF_SCOPE / PROJECT_ROLE_REQUIRED /
// PROJECT_ACCESS_REQUIRES_PRO; rate-limit: QUOTA_EXCEEDED /
// OVERAGE_CAP_EXCEEDED) compare equal so the corresponding sentinel
// matches either underlying code.
func (e *Error) Is(target error) bool {
	var t *Error
	if !errors.As(target, &t) {
		return false
	}
	if e.Code == t.Code {
		return true
	}
	return inAuthGroup(e.Code) && inAuthGroup(t.Code) ||
		inForbiddenGroup(e.Code) && inForbiddenGroup(t.Code) ||
		inRateLimitGroup(e.Code) && inRateLimitGroup(t.Code)
}

func inAuthGroup(code string) bool {
	return code == ErrCodeMissingAPIKey || code == ErrCodeInvalidAPIKey || code == ErrCodeAPIKeyExpired
}

func inForbiddenGroup(code string) bool {
	return code == ErrCodeForbidden || code == ErrCodeProjectOutOfScope ||
		code == ErrCodeProjectRoleRequired || code == ErrCodeProjectAccessRequiresPro
}

func inRateLimitGroup(code string) bool {
	return code == ErrCodeQuotaExceeded || code == ErrCodeOverageCapExceeded
}

// IsAuthError reports whether the response was 401 or 403 — invalid,
// missing, or unauthorized API key.
func (e *Error) IsAuthError() bool { return e.StatusCode == 401 || e.StatusCode == 403 }

// IsRateLimitError reports whether the response was 429 — too many requests.
func (e *Error) IsRateLimitError() bool { return e.StatusCode == 429 }

// IsValidationError reports whether the response was 400 — request payload
// failed validation.
func (e *Error) IsValidationError() bool { return e.StatusCode == 400 }

// IsNetworkError reports whether the error is a transport-level failure
// (DNS, connection refused, TLS) or a per-request timeout. Caller-aborted
// requests (ErrCodeAborted) and constructor-validation failures
// (ErrCodeInvalidOptions) do not count.
func (e *Error) IsNetworkError() bool {
	return e.Code == ErrCodeNetworkError || e.Code == ErrCodeTimeout
}

// IsRetryable reports whether the SDK considers this error retryable: a
// network failure, a timeout, a 5xx or a 429, except QUOTA_EXCEEDED,
// OVERAGE_CAP_EXCEEDED and STORAGE_ACCESS_DENIED, which last until the
// monthly reset or until the bucket access is restored. A DOWNLOAD_FAILED is
// never retryable, whatever the storage status. Caller-aborted requests,
// invalid_response (the same answer would come back) and io_error (the file
// still cannot be written) are never retryable. The SDK already retries
// internally up to the configured limit; this predicate is useful when an
// outer queue or scheduler decides whether to re-enqueue the job.
func (e *Error) IsRetryable() bool {
	switch e.Code {
	case ErrCodeAborted, ErrCodeDownloadFailed, ErrCodeInvalidResponse, ErrCodeIOError:
		return false
	}
	if isNonRetryableCode(e.Code) {
		return false
	}
	if e.IsNetworkError() {
		return true
	}
	if e.StatusCode >= 500 {
		return true
	}
	return e.StatusCode == 429
}

// isNonRetryableCode reports the codes that are never retried although
// their status is (a 429 or a 5xx): waiting and trying again cannot help.
func isNonRetryableCode(code string) bool {
	switch code {
	case ErrCodeQuotaExceeded, ErrCodeOverageCapExceeded, ErrCodeStorageAccessDenied:
		return true
	}
	return false
}

// Sentinel errors. Use with errors.Is for ergonomic call-site checks:
//
//	if errors.Is(err, polipage.ErrNotFound) {
//	    return nil // treat 404 as absent without further inspection
//	}
//
// Each sentinel is a zero-status *Error keyed by Code; (*Error).Is matches
// receivers whose Code equals the sentinel's, with three logical groups
// (auth, forbidden, rate-limit) that compare equal across related codes.
var (
	ErrUnauthorized          = &Error{Code: ErrCodeMissingAPIKey}         // also matches INVALID_API_KEY and API_KEY_EXPIRED
	ErrForbidden             = &Error{Code: ErrCodeForbidden}             // also matches PROJECT_OUT_OF_SCOPE, PROJECT_ROLE_REQUIRED and PROJECT_ACCESS_REQUIRES_PRO
	ErrNotFound              = &Error{Code: ErrCodeNotFound}              //
	ErrDocumentNotFound      = &Error{Code: ErrCodeDocumentNotFound}      //
	ErrDocumentGone          = &Error{Code: ErrCodeDocumentGone}          // 410 — document deleted or expired
	ErrValidation            = &Error{Code: ErrCodeValidationError}       //
	ErrRateLimit             = &Error{Code: ErrCodeQuotaExceeded}         // also matches OVERAGE_CAP_EXCEEDED
	ErrTimeout               = &Error{Code: ErrCodeTimeout}               //
	ErrAborted               = &Error{Code: ErrCodeAborted}               //
	ErrNetwork               = &Error{Code: ErrCodeNetworkError}          //
	ErrDownloadFailed        = &Error{Code: ErrCodeDownloadFailed}        //
	ErrInvalidResponse       = &Error{Code: ErrCodeInvalidResponse}       // 2xx API answer whose body is not JSON
	ErrIOError               = &Error{Code: ErrCodeIOError}               // RenderToFile could not write the file, or VerifyFile could not read it
	ErrOrganizationCancelled = &Error{Code: ErrCodeOrganizationCancelled} // 403 — subscription cancelled, service is read-only
	ErrOrganizationPurged    = &Error{Code: ErrCodeOrganizationPurged}    // 410 — organization data has been purged

	// Document integrity proof.
	ErrProofNotAvailable       = &Error{Code: ErrCodeProofNotAvailable}       // 404, the document has no recorded hash
	ErrProofSigningUnavailable = &Error{Code: ErrCodeProofSigningUnavailable} // 503, Poli Page cannot sign the proof now
)
