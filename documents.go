package polipage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"

	"github.com/poli-page/sdk-go/internal/constants"
	"github.com/poli-page/sdk-go/option"
)

// Documents is the stored-documents namespace exposed as client.Documents.
// It hosts the four lifecycle methods defined in spec §7.
type Documents struct {
	client *Client
}

// Get retrieves a stored document's descriptor with a fresh presigned URL.
// The returned descriptor's [DocumentDescriptor.DownloadPDF] uses the
// parent client for transport; calling it after the URL's ~15-minute TTL
// returns *Error{Code: ErrCodeDownloadFailed} — re-fetch via Get.
//
// Spec §7.1.
func (d *Documents) Get(ctx context.Context, id string, opts ...option.RequestOption) (*DocumentDescriptor, error) {
	per, err := resolvePerCall(opts)
	if err != nil {
		return nil, err
	}
	resp, err := d.client.get(ctx, constants.PathDocument(id), per)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var doc DocumentDescriptor
	if err := d.client.decodeJSON(resp, &doc); err != nil {
		return nil, err
	}
	if doc.Metadata == nil {
		doc.Metadata = make(RenderMetadata)
	}
	doc.client = d.client
	return &doc, nil
}

// Preview retrieves a stored document's paginated HTML. The engine does
// no work — this is a cheap read.
//
// The deployed API returns the HTML as text/html (not a JSON envelope)
// and the page count via the X-Document-Page-Count response header.
// Missing or unparseable headers are tolerated: PageCount defaults to 0.
//
// Spec §7.3.
func (d *Documents) Preview(ctx context.Context, id string, opts ...option.RequestOption) (*DocumentPreviewResult, error) {
	per, err := resolvePerCall(opts)
	if err != nil {
		return nil, err
	}
	resp, err := d.client.get(ctx, constants.PathDocumentPreview(id), per)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	html, pageCount, rerr := readPreview(resp)
	if rerr != nil {
		return nil, rerr
	}
	return &DocumentPreviewResult{HTML: html, PageCount: pageCount}, nil
}

// readPreview reads a preview answer, for [Documents.Preview] and
// [Render.Preview]: the body is the HTML and the page count comes from the
// X-Document-Page-Count header, 0 when it is missing or unparseable.
func readPreview(resp *http.Response) (html string, pageCount int, _ *Error) {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", 0, bodyReadError(resp.StatusCode, "failed to read response body: ", err)
	}
	if n, err := strconv.Atoi(resp.Header.Get(constants.HeaderDocumentPageCount)); err == nil {
		pageCount = n
	}
	return string(body), pageCount, nil
}

// Thumbnails generates page thumbnails for a stored document. Every
// option is optional: pass a zero [ThumbnailOptions] for the API defaults
// (JPEG, 400 px on the short side, every page).
//
// The deployed API expects the options wrapped under a top-level
// "thumbnails" key on the wire and returns the array under the same key —
// both are handled here so callers see a plain slice. With no option set
// the body is {}.
//
// Spec §7.4.
func (d *Documents) Thumbnails(ctx context.Context, id string, options ThumbnailOptions, opts ...option.RequestOption) ([]Thumbnail, error) {
	per, err := resolvePerCall(opts)
	if err != nil {
		return nil, err
	}
	var wire struct {
		Thumbnails *ThumbnailOptions `json:"thumbnails,omitempty"`
	}
	if options.ShortSide != 0 || options.Width != 0 || options.Format != "" || options.Quality != 0 || len(options.Pages) > 0 {
		wire.Thumbnails = &options
	}

	resp, err := d.client.post(ctx, constants.PathDocumentThumbnails(id), wire, per)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var envelope struct {
		Thumbnails []Thumbnail `json:"thumbnails"`
	}
	if err := d.client.decodeJSON(resp, &envelope); err != nil {
		return nil, err
	}
	return envelope.Thumbnails, nil
}

// Proof retrieves the integrity proof of a stored document: the proof of its
// generation and the same object signed by Poli Page as a compact JWS. Unlike
// the other Documents methods it also answers for a deleted or expired
// document ([DocumentProofDocument.State] is "available", "deleted" or
// "expired"). A document with no recorded hash gets
// *Error{Code: ErrCodeProofNotAvailable}.
//
// The SDK does not verify the signature: fetch /.well-known/jwks.json and
// use a JOSE library.
//
// Spec §7.7.
func (d *Documents) Proof(ctx context.Context, id string, opts ...option.RequestOption) (*DocumentProofResult, error) {
	per, err := resolvePerCall(opts)
	if err != nil {
		return nil, err
	}
	resp, err := d.client.get(ctx, constants.PathDocumentProof(id), per)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var result DocumentProofResult
	if err := d.client.decodeJSON(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// Verify looks up the documents of the key's organization, environment and
// project scope whose PDF has the given SHA-256, newest first. No match is an
// empty [VerifyResult.Matches], never an error. sha256 is sent as given: a
// value that is not 64 lowercase hex characters gets the API's
// 400 VALIDATION_ERROR.
//
// Spec §7.8.
func (d *Documents) Verify(ctx context.Context, sha256 string, opts ...option.RequestOption) (*VerifyResult, error) {
	per, err := resolvePerCall(opts)
	if err != nil {
		return nil, err
	}
	resp, err := d.client.post(ctx, constants.PathIntegrityVerify, struct {
		SHA256 string `json:"sha256"`
	}{sha256}, per)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var result VerifyResult
	if err := d.client.decodeJSON(resp, &result); err != nil {
		return nil, err
	}
	if result.Matches == nil {
		result.Matches = []IntegrityMatch{}
	}
	return &result, nil
}

// VerifyBytes hashes data with SHA-256 locally, exactly the bytes it is
// given, and calls [Documents.Verify]. The PDF is never uploaded.
//
// Spec §7.8.
func (d *Documents) VerifyBytes(ctx context.Context, data []byte, opts ...option.RequestOption) (*VerifyResult, error) {
	sum := sha256.Sum256(data)
	return d.Verify(ctx, hex.EncodeToString(sum[:]), opts...)
}

// VerifyFile hashes the file at path with SHA-256 locally, read as a stream
// in chunks (never whole into memory), and calls [Documents.Verify]. The file
// is never uploaded.
//
// path must be a regular file, or a symbolic link to one; this is checked
// before the file is opened. A file that cannot be read (missing, a
// directory, a FIFO or other non-regular file, unreadable) returns *Error
// with Code == ErrCodeIOError, no status, the message
// "Failed to read file: <path>: <reason>" (for example
// "Failed to read file: /in/invoice.pdf: no such file or directory"), the os
// error wrapped in Cause, and no request is sent. It is never retryable.
//
// Spec §7.8.
func (d *Documents) VerifyFile(ctx context.Context, path string, opts ...option.RequestOption) (*VerifyResult, error) {
	if _, err := resolvePerCall(opts); err != nil {
		return nil, err
	}
	hash, herr := hashFile(ctx, path)
	if herr != nil {
		return nil, herr
	}
	return d.Verify(ctx, hash, opts...)
}

// Delete soft-deletes a stored document. The PDF is purged from storage;
// metadata is retained for audit. Deleting an already-deleted document
// also succeeds: the API answers 204 either way.
//
// Spec §7.5.
func (d *Documents) Delete(ctx context.Context, id string, opts ...option.RequestOption) error {
	per, err := resolvePerCall(opts)
	if err != nil {
		return err
	}
	return d.client.delete(ctx, constants.PathDocument(id), per)
}
