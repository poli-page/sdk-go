package constants

import "testing"

func TestPathDocument_escapesID(t *testing.T) {
	t.Parallel()
	got := PathDocument("doc with space")
	want := "/v1/documents/doc%20with%20space"
	if got != want {
		t.Fatalf("PathDocument = %q, want %q", got, want)
	}
}

func TestPathDocumentPreview_escapesID(t *testing.T) {
	t.Parallel()
	got := PathDocumentPreview("doc/slash")
	want := "/v1/documents/doc%2Fslash/preview"
	if got != want {
		t.Fatalf("PathDocumentPreview = %q, want %q", got, want)
	}
}

func TestPathDocumentThumbnails_escapesID(t *testing.T) {
	t.Parallel()
	got := PathDocumentThumbnails("doc#hash")
	want := "/v1/documents/doc%23hash/thumbnails"
	if got != want {
		t.Fatalf("PathDocumentThumbnails = %q, want %q", got, want)
	}
}

func TestPathDocumentProof_escapesID(t *testing.T) {
	t.Parallel()
	got := PathDocumentProof("doc a/b")
	want := "/v1/documents/doc%20a%2Fb/proof"
	if got != want {
		t.Fatalf("PathDocumentProof = %q, want %q", got, want)
	}
}

func TestPathIntegrityVerify_constant(t *testing.T) {
	t.Parallel()
	if PathIntegrityVerify != "/v1/integrity/verify" {
		t.Errorf("PathIntegrityVerify = %q, want /v1/integrity/verify", PathIntegrityVerify)
	}
}

func TestPathRender_constants(t *testing.T) {
	t.Parallel()
	if PathRender != "/v1/render" {
		t.Errorf("PathRender = %q, want /v1/render", PathRender)
	}
}

func TestPathPreviewAndMe_constants(t *testing.T) {
	t.Parallel()
	if PathPreview != "/v1/preview" {
		t.Errorf("PathPreview = %q, want /v1/preview", PathPreview)
	}
	if PathMe != "/v1/me" {
		t.Errorf("PathMe = %q, want /v1/me", PathMe)
	}
}

func TestHeader_namesAreCanonical(t *testing.T) {
	t.Parallel()
	pairs := map[string]string{
		HeaderAuthorization:     "Authorization",
		HeaderContentType:       "Content-Type",
		HeaderAccept:            "Accept",
		HeaderUserAgent:         "User-Agent",
		HeaderIdempotencyKey:    "Idempotency-Key",
		HeaderRetryAfter:        "Retry-After",
		HeaderRequestID:         "X-Request-Id",
		HeaderDocumentPageCount: "X-Document-Page-Count",
	}
	for got, want := range pairs {
		if got != want {
			t.Errorf("header constant = %q, want canonical %q", got, want)
		}
	}
}
