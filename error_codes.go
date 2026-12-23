package polipage

// SDK-internal error codes. These do not appear in API responses; the SDK
// sets them on errors raised before, around, or after the HTTP call.
//
// One more value has no constant: "unknown_error", the code of an API error
// whose JSON body has no code or error string.
const (
	// ErrCodeInvalidOptions marks constructor or per-call option validation
	// failures (empty API key, malformed metadata, etc.).
	ErrCodeInvalidOptions = "invalid_options"
	// ErrCodeNetworkError marks DNS / connection / TLS failures.
	ErrCodeNetworkError = "network_error"
	// ErrCodeTimeout marks a per-request deadline being exceeded.
	ErrCodeTimeout = "timeout"
	// ErrCodeAborted marks caller-initiated cancellation (a canceled
	// context.Context). Never retryable.
	ErrCodeAborted = "aborted"
	// ErrCodeDownloadFailed marks a failure fetching a presigned PDF URL:
	// a non-2xx storage answer (with its status), a network failure, or a
	// download that outlasted the timeout (no status). Never retryable.
	ErrCodeDownloadFailed = "DOWNLOAD_FAILED"
	// ErrCodeInvalidResponse marks a 2xx API answer whose body is not JSON,
	// from a method that expects JSON (the render call, Documents.Get,
	// Documents.Thumbnails, Documents.Proof, Documents.Verify, Auth.Whoami). StatusCode is the
	// real 2xx; the JSON syntax
	// error is wrapped in Cause. Usually a proxy or captive portal between
	// the SDK and the API. Never retried.
	ErrCodeInvalidResponse = "invalid_response"
	// ErrCodeInternalError is the SDK-side fallback when the response body
	// is unparseable or missing. Distinct from ErrCodeAPIInternalError, which
	// has the same wire value but originates from the API.
	ErrCodeInternalError = "INTERNAL_ERROR"
	// ErrCodeIOError marks a file [RenderToFile] could not write (creating
	// the parent directory, the temporary file, writing it or renaming it
	// into place), or a file [Documents.VerifyFile] could not read (missing,
	// a directory or other non-regular file, unreadable). No status; never
	// retried. The underlying os error is
	// wrapped in Cause — use errors.As(*os.PathError) to inspect.
	ErrCodeIOError = "io_error"
)

// Known API error codes pass through verbatim from the deployed API.
// API_KEY_EXPIRED, ORGANIZATION_DELETION_SCHEDULED, ACCOUNT_DELETION_SCHEDULED
// (401), PROJECT_OUT_OF_SCOPE, PROJECT_ROLE_REQUIRED and
// PROJECT_ACCESS_REQUIRES_PRO (403) are never retried.
// Callers may see codes not in this list — the SDK preserves whatever the
// API returns.
const (
	ErrCodeMissingAPIKey            = "MISSING_API_KEY" //nolint:gosec // G101: error-code identifier, not a credential
	ErrCodeInvalidAPIKey            = "INVALID_API_KEY" //nolint:gosec // G101: error-code identifier, not a credential
	ErrCodeAPIKeyExpired            = "API_KEY_EXPIRED" //nolint:gosec // G101: error-code identifier, not a credential
	ErrCodeForbidden                = "FORBIDDEN"
	ErrCodeProjectOutOfScope        = "PROJECT_OUT_OF_SCOPE"
	ErrCodeProjectRoleRequired      = "PROJECT_ROLE_REQUIRED"
	ErrCodeProjectAccessRequiresPro = "PROJECT_ACCESS_REQUIRES_PRO"
	ErrCodeOrganizationCancelled    = "ORGANIZATION_CANCELLED"
	ErrCodeOrganizationPurged       = "ORGANIZATION_PURGED"
	ErrCodeOrganizationPaymentGrace = "ORGANIZATION_PAYMENT_GRACE"
	ErrCodeOrganizationMigrating    = "ORGANIZATION_MIGRATING"
	// ErrCodeOrganizationDeletionScheduled is a 401: the organization is
	// scheduled for deletion, so every call with its keys is refused, reads
	// included, until the deletion is cancelled. Not retried.
	ErrCodeOrganizationDeletionScheduled = "ORGANIZATION_DELETION_SCHEDULED"
	// ErrCodeAccountDeletionScheduled is a 401 for a personal key whose
	// owner's account deletion is scheduled. Service account keys keep
	// working. Not retried.
	ErrCodeAccountDeletionScheduled = "ACCOUNT_DELETION_SCHEDULED"
	ErrCodeEnvironmentMismatch      = "ENVIRONMENT_MISMATCH"
	ErrCodeEnvironmentProtected     = "ENVIRONMENT_PROTECTED"
	// ErrCodeEnvironmentNotFound is a 404 the render routes declare; a key
	// cannot meet it, since deleting an environment revokes its keys.
	ErrCodeEnvironmentNotFound        = "ENVIRONMENT_NOT_FOUND"
	ErrCodeNotFound                   = "NOT_FOUND"
	ErrCodeProjectNotFound            = "PROJECT_NOT_FOUND"
	ErrCodeProjectNotInEnvironment    = "PROJECT_NOT_IN_ENVIRONMENT"
	ErrCodeTemplateNotFound           = "TEMPLATE_NOT_FOUND"
	ErrCodeDocumentNotFound           = "DOCUMENT_NOT_FOUND"
	ErrCodeDocumentGone               = "DOCUMENT_GONE"
	ErrCodeValidationError            = "VALIDATION_ERROR"
	ErrCodeMissingData                = "MISSING_DATA"
	ErrCodeMissingTemplateSlug        = "MISSING_TEMPLATE_SLUG"
	ErrCodeProjectRequiredForDocument = "PROJECT_REQUIRED_FOR_DOCUMENT"
	ErrCodeTemplateError              = "TEMPLATE_ERROR"
	ErrCodeTemplateUnsafe             = "TEMPLATE_UNSAFE"
	// ErrCodeTemplateHTMLMissing is a 500: a render or preview found the
	// template but not its stored HTML. Retried like any 5xx.
	ErrCodeTemplateHTMLMissing    = "TEMPLATE_HTML_MISSING"
	ErrCodeEmptyDocument          = "EMPTY_DOCUMENT"
	ErrCodeRenderBodyTooLarge     = "RENDER_BODY_TOO_LARGE"
	ErrCodeDocumentTooLarge       = "DOCUMENT_TOO_LARGE"
	ErrCodeThumbnailsNotAvailable = "THUMBNAILS_NOT_AVAILABLE"
	ErrCodeQuotaExceeded          = "QUOTA_EXCEEDED"
	ErrCodeOverageCapExceeded     = "OVERAGE_CAP_EXCEEDED"
	ErrCodeRateLimitExceeded      = "RATE_LIMIT_EXCEEDED"
	// ErrCodePublishInProgress is a 503 answered while a publish locks the
	// project in the key's environment. Retried like any 5xx, honouring
	// Retry-After.
	ErrCodePublishInProgress   = "PUBLISH_IN_PROGRESS"
	ErrCodeStorageAccessDenied = "STORAGE_ACCESS_DENIED"
	// ErrCodeStorageError is a 500: the lookup of the organization's storage
	// failed. Retried like any 5xx.
	ErrCodeStorageError  = "STORAGE_ERROR"
	ErrCodeRenderTimeout = "RENDER_TIMEOUT"
	// ErrCodeProofNotAvailable is a 404 from Documents.Proof: the document
	// has no recorded hash, so there is nothing to prove. Not retried.
	ErrCodeProofNotAvailable = "PROOF_NOT_AVAILABLE"
	// ErrCodeProofSigningUnavailable is a 503 from Documents.Proof: Poli Page
	// cannot sign right now. Retried like any 5xx.
	ErrCodeProofSigningUnavailable = "PROOF_SIGNING_UNAVAILABLE"
	// ErrCodeAPIInternalError shares the wire value "INTERNAL_ERROR" with
	// ErrCodeInternalError; kept as a separate constant for call-site clarity.
	ErrCodeAPIInternalError = "INTERNAL_ERROR"
)
