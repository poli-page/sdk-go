package polipage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// errNotRegularFile is the reason RenderToFile refuses an existing target
// that is not a regular file.
var errNotRegularFile = errors.New("not a regular file")

// maxSymlinkHops bounds the symlinks RenderToFile follows to find the file it
// writes, so a link loop fails instead of spinning.
const maxSymlinkHops = 40

// RenderToFile renders a PDF and streams the bytes to path. Parent
// directories are created if missing; an existing file at path is
// replaced. Memory-bounded — streaming via io.Copy regardless of PDF size.
//
// When path is a symbolic link (or a chain of them), the file it points to
// is written and the link stays a link. The PDF is written to a temporary
// file next to that file, which is renamed over it only once the whole PDF
// is written. When anything fails (the render, the download or the write),
// the target is left untouched: an existing file keeps its content and a
// missing one is not created. The directory and the temporary file are
// prepared before the render, so a path that cannot be written costs no
// render.
//
// An existing target keeps its permission bits, without setuid, setgid or
// sticky. Because the PDF replaces it with a new file, its owner and group
// become those of the calling process, and other hard links to it keep the
// old content. An existing target that is not writable (a read-only file) or
// not a regular file (a directory, FIFO, socket or device such as
// /dev/stdout) is not replaced: RenderToFile fails before any API call, with
// the reason "not a regular file" for the latter. To write the PDF to a pipe
// or to stdout, copy [Render.PDFStream] into it instead.
//
// Errors from the render call and the download propagate as-is (typed
// *Error, see [Render.PDFStream]). A file that cannot be written surfaces as
// *Error with Code == ErrCodeIOError, no status, the message
// "Failed to write PDF: <path>: <reason>", where <reason> is the os error's
// own text (for example "Failed to write PDF: /out/invoice.pdf: permission
// denied"), and that error wrapped in Cause. It is never retryable.
//
// Callers should reuse a single *Client across calls. RenderToFile is a free
// function because it is a thin convenience over Render.PDFStream that makes
// no other network call.
func RenderToFile(ctx context.Context, c *Client, in RenderInput, path string) error {
	target, err := resolveTarget(path)
	if err != nil {
		return writeError(path, err)
	}
	// os.CreateTemp creates the file 0600; an existing target's mode is put
	// on it before the rename, a new target gets the usual 0644.
	mode := fs.FileMode(0o644)
	switch info, err := os.Stat(target); {
	case err == nil && !info.Mode().IsRegular():
		// A directory, FIFO, socket or device: judged by its attributes,
		// never opened, and never replaced by the rename.
		return writeError(path, &fs.PathError{Op: "open", Path: target, Err: errNotRegularFile})
	case err == nil:
		// Opened for writing, not truncated: a read-only target is refused
		// here, before the render, rather than replaced by the rename.
		f, err := os.OpenFile(target, os.O_WRONLY, 0)
		if err != nil {
			return writeError(path, err)
		}
		_ = f.Close()
		mode = info.Mode().Perm()
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return writeError(path, err)
	}

	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return writeError(path, err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		return writeError(path, err)
	}
	renamed := false
	defer func() {
		if !renamed {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()

	body, err := c.Render.PDFStream(ctx, in)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()

	src := &readErrorReader{r: body}
	if _, err := io.Copy(tmp, src); err != nil {
		if src.err != nil {
			// The download failed: already an *Error (DOWNLOAD_FAILED, aborted).
			return src.err
		}
		return writeError(path, err)
	}
	if err := tmp.Chmod(mode); err != nil {
		return writeError(path, err)
	}
	if err := tmp.Close(); err != nil {
		return writeError(path, err)
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return writeError(path, err)
	}
	renamed = true
	return nil
}

// resolveTarget returns the file RenderToFile writes for path: path itself,
// or, when path is a symbolic link, the file at the end of its chain of
// links, which may not exist yet. A relative link is resolved against the
// real directory of the link, the way the OS follows it.
func resolveTarget(path string) (string, error) {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real, nil
	}
	// The chain ends at a missing file (or path itself is missing): follow
	// it hop by hop.
	cur := path
	for range maxSymlinkHops {
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return cur, nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			return cur, nil
		}
		link, err := os.Readlink(cur)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(link) {
			link = filepath.Join(realDir(filepath.Dir(cur)), link)
		}
		cur = link
	}
	return "", &fs.PathError{Op: "open", Path: path, Err: syscall.ELOOP}
}

// realDir is dir with its symbolic links resolved, or dir as it is when it
// cannot be resolved (it does not exist yet: RenderToFile creates it).
func realDir(dir string) string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return dir
}

// writeError is RenderToFile's error for a file it could not write. The
// reason names the path the caller passed, never the temporary file, with
// the os error's own text; the os error itself is the Cause.
func writeError(path string, err error) *Error {
	return &Error{Code: ErrCodeIOError, Message: fmt.Sprintf("Failed to write PDF: %s: %s", path, errorReason(err)), Cause: err}
}

// readError is VerifyFile's error for a file it could not read, built like
// [writeError]: the reason names the path the caller passed, with the os
// error's own text; the os error itself is the Cause.
func readError(path string, err error) *Error {
	return &Error{Code: ErrCodeIOError, Message: fmt.Sprintf("Failed to read file: %s: %s", path, errorReason(err)), Cause: err}
}

// errorReason is the text of the os error itself, without the operation and
// path of an *fs.PathError or *os.LinkError.
func errorReason(err error) string {
	var pathErr *fs.PathError
	var linkErr *os.LinkError
	switch {
	case errors.As(err, &linkErr):
		return linkErr.Err.Error()
	case errors.As(err, &pathErr):
		return pathErr.Err.Error()
	}
	return err.Error()
}

// hashFile returns the SHA-256 of the regular file at path, read as a stream
// in chunks so that memory stays bounded whatever the file's size. The
// path's attributes are checked first, following symbolic links: anything but
// a regular file (a directory, FIFO, socket or device) is refused without
// being opened, because opening a FIFO blocks until a writer shows up. A
// failure is an *Error with Code == ErrCodeIOError; a canceled ctx stops the
// read with Code == ErrCodeAborted (or ErrCodeTimeout).
func hashFile(ctx context.Context, path string) (string, *Error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", readError(path, err)
	}
	if !info.Mode().IsRegular() {
		return "", readError(path, &fs.PathError{Op: "open", Path: path, Err: errNotRegularFile})
	}
	f, err := os.Open(path)
	if err != nil {
		return "", readError(path, err)
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	src := &ctxReader{ctx: ctx, r: f}
	if _, err := io.Copy(h, src); err != nil {
		if src.ctxErr != nil {
			return "", mapContextError(src.ctxErr)
		}
		return "", readError(path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ctxReader stops reading once its context is done, remembering why, so that
// a cancellation is told apart from a failed read.
type ctxReader struct {
	ctx    context.Context
	r      io.Reader
	ctxErr error
}

func (r *ctxReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		r.ctxErr = err
		return 0, err
	}
	return r.r.Read(p)
}

// readErrorReader remembers the error its reader returned, so that an
// io.Copy failure can be told apart: a read error is the download's, any
// other is the file's.
type readErrorReader struct {
	r   io.Reader
	err error
}

func (r *readErrorReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		r.err = err
	}
	return n, err
}
