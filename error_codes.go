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
	// ErrCodeNetworkError marks DNS / connection / TLS failures. Retryable.
	ErrCodeNetworkError = "network_error"
	// ErrCodeTimeout marks a per-request deadline being exceeded. Retryable, but
	// the SDK itself never retries the caller's own context deadline.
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
	// ErrCodeInternalError marks an internal error of the API (500), an error answer
	// whose body is cut short or not JSON (message "HTTP <status>", real status
	// kept), or a 2xx JSON body of an unexpected shape. Retryable on a 5xx or a
	// 429 only.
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
	// ErrCodeMissingAPIKey is a 401: no API key in the request.
	ErrCodeMissingAPIKey = "MISSING_API_KEY" //nolint:gosec // G101: error-code identifier, not a credential
	// ErrCodeInvalidAPIKey is a 401: the API key is malformed, revoked, or its
	// environment or service account is deleted or disabled.
	ErrCodeInvalidAPIKey = "INVALID_API_KEY" //nolint:gosec // G101: error-code identifier, not a credential
	// ErrCodeAPIKeyExpired is a 401: the key's expiry has passed. Create a new key
	// in the dashboard and update POLI_PAGE_API_KEY. Not retried.
	ErrCodeAPIKeyExpired = "API_KEY_EXPIRED" //nolint:gosec // G101: error-code identifier, not a credential
	// ErrCodeForbidden marks a key without access to the requested resource.
	ErrCodeForbidden = "FORBIDDEN"
	// ErrCodeProjectOutOfScope marks a key restricted to other projects than the
	// one rendered. Use a key that includes the project. Not retried.
	ErrCodeProjectOutOfScope = "PROJECT_OUT_OF_SCOPE"
	// ErrCodeProjectRoleRequired marks a role too low on this restricted project
	// (the body names requiredRole). Ask a maintainer of the project, or an owner or
	// admin, for it. Not retried.
	ErrCodeProjectRoleRequired = "PROJECT_ROLE_REQUIRED"
	// ErrCodeProjectAccessRequiresPro marks project-level access, which needs the
	// Pro plan or above. Not retried.
	ErrCodeProjectAccessRequiresPro = "PROJECT_ACCESS_REQUIRES_PRO"
	// ErrCodeOrganizationCancelled marks a cancelled organization.
	ErrCodeOrganizationCancelled = "ORGANIZATION_CANCELLED"
	// ErrCodeOrganizationPurged marks a purged organization.
	ErrCodeOrganizationPurged = "ORGANIZATION_PURGED"
	// ErrCodeOrganizationPaymentGrace marks an organization whose billing is past
	// due: it is read-only.
	ErrCodeOrganizationPaymentGrace = "ORGANIZATION_PAYMENT_GRACE"
	// ErrCodeOrganizationMigrating marks an organization being migrated.
	// Retryable.
	ErrCodeOrganizationMigrating = "ORGANIZATION_MIGRATING"
	// ErrCodeOrganizationDeletionScheduled is a 401: the organization is
	// scheduled for deletion, so every call with its keys is refused, reads
	// included, until the deletion is cancelled. Not retried.
	ErrCodeOrganizationDeletionScheduled = "ORGANIZATION_DELETION_SCHEDULED"
	// ErrCodeAccountDeletionScheduled is a 401 for a personal key whose
	// owner's account deletion is scheduled. Service account keys keep
	// working. Not retried.
	ErrCodeAccountDeletionScheduled = "ACCOUNT_DELETION_SCHEDULED"
	// ErrCodeEnvironmentMismatch marks a resource of another environment than the
	// key's.
	ErrCodeEnvironmentMismatch = "ENVIRONMENT_MISMATCH"
	// ErrCodeEnvironmentProtected marks a protected environment: this key may not
	// delete its documents (a service key may).
	ErrCodeEnvironmentProtected = "ENVIRONMENT_PROTECTED"
	// ErrCodeEnvironmentNotFound is a 404 the render routes declare; a key
	// cannot meet it, since deleting an environment revokes its keys.
	ErrCodeEnvironmentNotFound = "ENVIRONMENT_NOT_FOUND"
	// ErrCodeNotFound marks a resource that does not exist.
	ErrCodeNotFound = "NOT_FOUND"
	// ErrCodeProjectNotFound marks a slug no project matches.
	ErrCodeProjectNotFound = "PROJECT_NOT_FOUND"
	// ErrCodeProjectNotInEnvironment marks a project that is not published in the
	// key's environment.
	ErrCodeProjectNotInEnvironment = "PROJECT_NOT_IN_ENVIRONMENT"
	// ErrCodeTemplateNotFound marks a slug no template of the published project
	// matches.
	ErrCodeTemplateNotFound = "TEMPLATE_NOT_FOUND"
	// ErrCodeDocumentNotFound marks an id no stored document matches.
	ErrCodeDocumentNotFound = "DOCUMENT_NOT_FOUND"
	// ErrCodeDocumentGone marks a document that was deleted or has expired.
	ErrCodeDocumentGone = "DOCUMENT_GONE"
	// ErrCodeValidationError marks a request that failed validation (unknown field,
	// bad value).
	ErrCodeValidationError = "VALIDATION_ERROR"
	// ErrCodeMissingData marks a request body without the required data field.
	ErrCodeMissingData = "MISSING_DATA"
	// ErrCodeMissingTemplateSlug marks a request without a template slug.
	ErrCodeMissingTemplateSlug = "MISSING_TEMPLATE_SLUG"
	// ErrCodeProjectRequiredForDocument marks an empty RenderInput.Project
	// ("project is required"), checked before any request.
	ErrCodeProjectRequiredForDocument = "PROJECT_REQUIRED_FOR_DOCUMENT"
	// ErrCodeTemplateError marks a template that failed to render with the supplied
	// data.
	ErrCodeTemplateError = "TEMPLATE_ERROR"
	// ErrCodeTemplateUnsafe is a 400: the template, a partial or an SVG asset holds
	// script or another injection attempt; Message (the API's detail) names the
	// first construct found. Not retryable: fix the template.
	ErrCodeTemplateUnsafe = "TEMPLATE_UNSAFE"
	// ErrCodeTemplateHTMLMissing is a 500: a render or preview found the
	// template but not its stored HTML. Retried like any 5xx.
	ErrCodeTemplateHTMLMissing = "TEMPLATE_HTML_MISSING"
	// ErrCodeEmptyDocument marks a render that produced no pages.
	ErrCodeEmptyDocument = "EMPTY_DOCUMENT"
	// ErrCodeRenderBodyTooLarge marks a request body over the render size limit.
	ErrCodeRenderBodyTooLarge = "RENDER_BODY_TOO_LARGE"
	// ErrCodeDocumentTooLarge marks a document over the engine's size or complexity
	// limit.
	ErrCodeDocumentTooLarge = "DOCUMENT_TOO_LARGE"
	// ErrCodeUnsupportedFeature is a 422: the document uses something the
	// renderer does not support; Message (the API's detail) names it. Not
	// retryable: change the template.
	ErrCodeUnsupportedFeature = "UNSUPPORTED_FEATURE"
	// ErrCodeThumbnailsNotAvailable marks an organization whose plan does not
	// include thumbnails.
	ErrCodeThumbnailsNotAvailable = "THUMBNAILS_NOT_AVAILABLE"
	// ErrCodeQuotaExceeded is a 429: the monthly quota is reached. Not retryable:
	// it lasts until the monthly reset.
	ErrCodeQuotaExceeded = "QUOTA_EXCEEDED"
	// ErrCodeOverageCapExceeded is a 429: the overage cap is reached. Not
	// retryable: it lasts until the monthly reset.
	ErrCodeOverageCapExceeded = "OVERAGE_CAP_EXCEEDED"
	// ErrCodeRateLimitExceeded marks too many requests. Retryable.
	ErrCodeRateLimitExceeded = "RATE_LIMIT_EXCEEDED"
	// ErrCodePublishInProgress is a 503 answered while a publish locks the
	// project in the key's environment. Retried like any 5xx, honouring
	// Retry-After.
	ErrCodePublishInProgress = "PUBLISH_IN_PROGRESS"
	// ErrCodeStorageAccessDenied is a 502: the organization's own storage bucket
	// refuses access. Not retryable: restore the bucket role, then call again.
	ErrCodeStorageAccessDenied = "STORAGE_ACCESS_DENIED"
	// ErrCodeStorageError is a 500: the lookup of the organization's storage
	// failed. Retried like any 5xx.
	ErrCodeStorageError = "STORAGE_ERROR"
	// ErrCodeRenderTimeout marks a render that did not finish in time. Retryable.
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
