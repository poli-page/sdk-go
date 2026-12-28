package contractpin

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// retries is how many times a download is tried again: with a first pause of one
// second, about a minute, as the curl that fetches contract.json in ci.yml.
const retries = 6

// Fetch GETs url, a file of the pinned commit, and tries again after a
// transport error, a 429 or a 5xx, pausing twice as long each time.
func Fetch(ctx context.Context, url string, pause time.Duration) ([]byte, error) {
	for retry := 0; ; retry++ {
		body, status, err := get(ctx, url)
		if status == http.StatusNotFound {
			return nil, fmt.Errorf("GET %s: HTTP 404: the api-contract.pin commit has no such file", url)
		}
		if err == nil && status == http.StatusOK {
			return body, nil
		}
		transient := err != nil || status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
		if !transient || retry == retries || ctx.Err() != nil {
			return nil, fmt.Errorf("GET %s: HTTP %d %v", url, status, err)
		}
		time.Sleep(pause << retry)
	}
}

// get is one GET; the status is 0 when no answer came.
func get(ctx context.Context, url string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	return body, resp.StatusCode, err
}
