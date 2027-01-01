package polipage

import (
	"github.com/poli-page/sdk-go/internal/clientconfig"
)

// PageFormat is a canonical Poli Page page format. Values match the
// strings accepted by the deployed API and shared across every SDK.
type PageFormat string

// Canonical page formats. See the platform spec for the authoritative list.
const (
	PageFormatA3        PageFormat = "A3"
	PageFormatA4        PageFormat = "A4"
	PageFormatA5        PageFormat = "A5"
	PageFormatA6        PageFormat = "A6"
	PageFormatB4        PageFormat = "B4"
	PageFormatB5        PageFormat = "B5"
	PageFormatLetter    PageFormat = "Letter"
	PageFormatLegal     PageFormat = "Legal"
	PageFormatTabloid   PageFormat = "Tabloid"
	PageFormatExecutive PageFormat = "Executive"
	PageFormatStatement PageFormat = "Statement"
	PageFormatFolio     PageFormat = "Folio"
)

// Orientation is the page orientation: portrait or landscape.
type Orientation string

// Canonical orientations.
const (
	OrientationPortrait  Orientation = "portrait"
	OrientationLandscape Orientation = "landscape"
)

// RenderMetadata is free-form caller metadata forwarded to the API and
// echoed on responses that support it. Values must be primitives (string,
// number, bool); nested maps and slices are rejected at serialise time
// with *Error{Code: ErrCodeInvalidOptions}.
type RenderMetadata = map[string]any

// RenderInput is the input of every render method: a template of a
// project, rendered with the project's copy published in the API key's
// environment. Only these seven fields are sent; unset optional fields are
// omitted from the wire.
type RenderInput struct {
	// Required.

	// Project is the slug of the project.
	Project string `json:"project"`
	// Template is the slug of the template in that project.
	Template string `json:"template"`
	// Data fills the template.
	Data map[string]any `json:"data"`

	// Optional — omitted from the wire when unset.

	// Format is the page format.
	Format PageFormat `json:"format,omitempty"`
	// Orientation is the page orientation.
	Orientation Orientation `json:"orientation,omitempty"`
	// Locale is the locale the template formats with.
	Locale string `json:"locale,omitempty"`
	// Metadata is stored with the document; its values are primitives.
	Metadata RenderMetadata `json:"metadata,omitempty"`
}

// RetryEvent is delivered to the OnRetry hook before each retry sleep.
// Aliased to [clientconfig.RetryEvent] so option.WithOnRetry and the
// re-export here can both spell the type identically.
type RetryEvent = clientconfig.RetryEvent

// PreviewResult is the result of [Render.Preview]: the paginated HTML of a
// render input and its page count.
type PreviewResult struct {
	HTML      string
	PageCount int
}

// Identity is the result of [Auth.Whoami]: who the client's API key is, and
// in which organization and environment. String values are returned as the
// API sent them. The timestamps are ISO 8601.
type Identity struct {
	Auth IdentityAuth `json:"auth"`
	Key  IdentityKey  `json:"key"`
	Org  IdentityOrg  `json:"org"`
}

// IdentityAuth is how the key authenticates and what it may reach.
type IdentityAuth struct {
	// Mode is "api-key".
	Mode string `json:"mode"`
	// KeyType is "standard" or "service".
	KeyType string `json:"keyType"`
	// Environment is the name of the key's environment.
	Environment string `json:"environment"`
	// Role is the service account's role for a service key; nil for a
	// standard key.
	Role *string `json:"role"`
	// ExpiresAt is when the key expires; nil when it never does.
	ExpiresAt *string `json:"expiresAt"`
	// Projects holds the slugs of the projects the key is restricted to; nil
	// when it reaches every project.
	Projects []string `json:"projects"`
	// ServiceAccount owns a service key; nil for a standard key.
	ServiceAccount *IdentityServiceAccount `json:"serviceAccount"`
}

// IdentityServiceAccount is the service account owning a service key.
type IdentityServiceAccount struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// IdentityKey describes the API key itself, never its secret.
type IdentityKey struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Prefix    string `json:"prefix"`
	Preview   string `json:"preview"`
	CreatedAt string `json:"createdAt"`
	// LastUsedAt is nil before the key's first use.
	LastUsedAt *string `json:"lastUsedAt"`
}

// IdentityOrg is the key's organization.
type IdentityOrg struct {
	ID              string `json:"id"`
	Slug            string `json:"slug"`
	Name            string `json:"name"`
	Tier            string `json:"tier"`
	LifecycleStatus string `json:"lifecycleStatus"`
}

// DocumentPreviewResult is the result of [Documents.Preview] — the
// paginated HTML for an already-stored document and the page count the
// engine emitted at render time.
type DocumentPreviewResult struct {
	HTML      string
	PageCount int
}

// ThumbnailFormat is the image format for a generated thumbnail. The API
// default is JPEG, which also accepts a Quality option.
type ThumbnailFormat string

// Canonical thumbnail formats.
const (
	ThumbnailFormatJPEG ThumbnailFormat = "jpeg"
	ThumbnailFormatWebP ThumbnailFormat = "webp"
	ThumbnailFormatPNG  ThumbnailFormat = "png"
)

// ThumbnailOptions configures a thumbnail-generation request. Every field
// is optional: a zero value is not sent and the API applies its default.
// The SDK does not check bounds; the API answers 400 VALIDATION_ERROR.
type ThumbnailOptions struct {
	// ShortSide is the short side of each page in pixels, whatever its
	// orientation, 50-2000. API default: 400.
	ShortSide int `json:"shortSide,omitempty"`
	// Width is the former name of ShortSide. The API refuses both together.
	//
	// Deprecated: use ShortSide.
	Width int `json:"width,omitempty"`
	// Format selects jpeg, webp or png. API default: jpeg.
	Format ThumbnailFormat `json:"format,omitempty"`
	// Quality is the JPEG quality 1-100. Only valid when Format is JPEG.
	Quality int `json:"quality,omitempty"`
	// Pages selects specific 1-based page numbers. Empty means all pages.
	Pages []int `json:"pages,omitempty"`
}

// Thumbnail is a single page thumbnail returned by [Documents.Thumbnails].
// Data is base64-encoded image bytes; the caller decodes via
// encoding/base64.StdEncoding.DecodeString as needed.
type Thumbnail struct {
	Page        int    `json:"page"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	ContentType string `json:"contentType"`
	Data        string `json:"data"`
}

// Diagnostic is something a render did silently, reported in
// [DocumentDescriptor.Diagnostics].
type Diagnostic struct {
	// Kind is "clipped", "missing-asset", "dropped-font", "missing-character",
	// "ignored-attribute", "ignored-style", or any value a newer API adds,
	// returned as the API sent it. The API contract does not say whether
	// ElementID or Path comes with the last three named kinds: read Message.
	Kind    string `json:"kind"`
	Message string `json:"message"`
	// ElementID is the id of the element, sent for "clipped"; empty when not
	// sent.
	ElementID string `json:"elementId,omitempty"`
	// Path is the path of the asset or font, sent for "missing-asset" and
	// "dropped-font"; empty when not sent.
	Path string `json:"path,omitempty"`
}

// DocumentDescriptor is a stored document returned by [Render.Document]
// and [Documents.Get]. Top-level fields are system-controlled; Metadata
// echoes caller-supplied data.
//
// Nullable wire fields (ProjectID, ProjectSlug, TemplateID, TemplateSlug,
// APIKeyID, Orientation, Locale, SHA256, DeleteAfter) are *string so the
// SDK can distinguish JSON null from an empty string.
type DocumentDescriptor struct {
	DocumentID     string `json:"documentId"`
	OrganizationID string `json:"organizationId"`

	ProjectID    *string `json:"projectId"`
	ProjectSlug  *string `json:"projectSlug"`
	TemplateID   *string `json:"templateId"`
	TemplateSlug *string `json:"templateSlug"`
	APIKeyID     *string `json:"apiKeyId"`

	// Environment is the name of the environment the document was rendered
	// in ("sandbox", "live", or any other environment of the organization),
	// returned as the API sent it.
	Environment string     `json:"environment"`
	Format      PageFormat `json:"format"`

	Orientation *string `json:"orientation"`
	Locale      *string `json:"locale"`

	PageCount int   `json:"pageCount"`
	SizeBytes int64 `json:"sizeBytes"`

	// SHA256 is the SHA-256 of the PDF, 64 lowercase hex characters. Nil
	// when the API recorded none, or when it predates the integrity proof
	// (API before 0.19) and does not send the field.
	SHA256 *string `json:"sha256"`

	CreatedAt string `json:"createdAt"`

	// DeleteAfter is when the API deletes the document (ISO 8601), nil when
	// it is kept until deleted, or when the API predates 0.26 and does not
	// send the field. The SDK never compares it with its own clock: a
	// document past it is the API's 410 DOCUMENT_GONE.
	DeleteAfter *string `json:"deleteAfter"`

	// Storage is how the document is stored ("ephemeral", "permanent", or
	// any value a newer API adds), returned as the API sent it. Empty when
	// the API predates 0.26 and does not send the field.
	Storage string `json:"storage"`

	// ExpiresAt is when PresignedPDFURL stops working, not the document.
	ExpiresAt string `json:"expiresAt"`

	// Metadata is the caller-supplied metadata echoed by the server. Always
	// non-nil after a successful decode — a server null is normalised to an
	// empty map so callers can range without a nil check.
	Metadata RenderMetadata `json:"metadata"`

	// Diagnostics is what the render did silently. Empty, not nil, when the
	// API reported nothing; nil when the response has no such field
	// ([Documents.Get], or an older API).
	Diagnostics []Diagnostic `json:"diagnostics,omitzero"`

	// PresignedPDFURL has a ~15-minute TTL. Re-fetch via Documents.Get when
	// expired.
	PresignedPDFURL string `json:"presignedPdfUrl"`

	// client is the parent SDK client used to fetch the presigned PDF URL.
	// Set by the SDK after JSON-decode; nil for descriptors built outside
	// of a Render.Document / Documents.Get call.
	client *Client
}

// DocumentProofResult is the result of [Documents.Proof]: the proof of a
// document's generation and the same object signed by Poli Page as a
// compact JWS (ES256). The SDK does not verify the signature; use a JOSE
// library with the keys of /.well-known/jwks.json. JWS holds the whole
// signed payload, including fields this SDK does not know.
type DocumentProofResult struct {
	Proof DocumentProof `json:"proof"`
	JWS   string        `json:"jws"`
}

// DocumentProof is the payload of a proof. Type, Version and
// Document.State are open sets: values this SDK does not know come back
// unchanged. Fields it does not know are dropped; the JWS still holds them.
type DocumentProof struct {
	// Iss is the issuer of the proof.
	Iss string `json:"iss"`
	// IAT is the issue time, in seconds since the epoch.
	IAT int64 `json:"iat"`
	// Type is the kind of proof, "poli-page.document-proof" today.
	Type string `json:"type"`
	// Version is the version of the payload layout, 1 today.
	Version  int                   `json:"version"`
	Document DocumentProofDocument `json:"document"`
	Hashes   DocumentProofHashes   `json:"hashes"`
	// EngineVersion is the version of the rendering engine; nil when it was
	// not recorded.
	EngineVersion *string `json:"engineVersion"`
}

// DocumentProofDocument is the document a proof is about.
type DocumentProofDocument struct {
	ID             string  `json:"id"`
	OrganizationID string  `json:"organizationId"`
	ProjectID      *string `json:"projectId"`
	ProjectSlug    *string `json:"projectSlug"`
	TemplateSlug   *string `json:"templateSlug"`
	// Environment is the name of the environment the document was rendered
	// in, returned as the API sent it.
	Environment string `json:"environment"`
	CreatedAt   string `json:"createdAt"`
	PageCount   int    `json:"pageCount"`
	SizeBytes   int64  `json:"sizeBytes"`
	Format      string `json:"format"`
	// State is "available", "deleted" or "expired" today; an open set,
	// returned as the API sent it.
	State string `json:"state"`
}

// DocumentProofHashes are the hashes recorded for a document.
type DocumentProofHashes struct {
	// PdfSha256 is the SHA-256 of the PDF, 64 lowercase hex characters.
	PdfSha256 string `json:"pdfSha256"`
	// DataSha256 is the hash of the render's data in canonical form; nil
	// when not recorded.
	DataSha256 *string `json:"dataSha256"`
	// BundleHash is the hash of the template bundle; nil when not recorded.
	BundleHash *string `json:"bundleHash"`
}

// VerifyResult is the result of [Documents.Verify], [Documents.VerifyBytes]
// and [Documents.VerifyFile]. Matches is never nil: no match is an empty
// slice, never an error.
type VerifyResult struct {
	Matches []IntegrityMatch `json:"matches"`
}

// IntegrityMatch is a document whose PDF has the hash that was verified.
type IntegrityMatch struct {
	DocumentID   string  `json:"documentId"`
	ProjectSlug  *string `json:"projectSlug"`
	TemplateSlug *string `json:"templateSlug"`
	// Environment is the name of the environment the document was rendered
	// in, returned as the API sent it.
	Environment string `json:"environment"`
	CreatedAt   string `json:"createdAt"`
	// State is "available", "deleted" or "expired" today; an open set,
	// returned as the API sent it.
	State string `json:"state"`
}
