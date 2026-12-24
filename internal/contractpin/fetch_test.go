package contractpin_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/poli-page/sdk-go/internal/contractpin"
)

// Fetch tries again only after a failure that can pass on its own.
func TestFetch(t *testing.T) {
	const dropped = 0 // the connection closes without an answer
	for name, tc := range map[string]struct {
		answers  []int // one per request; the last one repeats
		requests int
		wantErr  string // empty: the body comes back
	}{
		"200":                  {answers: []int{200}, requests: 1},
		"503 then 200":         {answers: []int{503, 200}, requests: 2},
		"429 twice then 200":   {answers: []int{429, 429, 200}, requests: 3},
		"dropped then 200":     {answers: []int{dropped, 200}, requests: 2},
		"404 fails at once":    {answers: []int{404}, requests: 1, wantErr: "HTTP 404: the api-contract.pin commit has no such file"},
		"403 fails at once":    {answers: []int{403}, requests: 1, wantErr: "HTTP 403"},
		"500 every time fails": {answers: []int{500}, requests: 4, wantErr: "HTTP 500"},
	} {
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				status := tc.answers[min(int(requests.Add(1)), len(tc.answers))-1]
				if status == dropped {
					panic(http.ErrAbortHandler)
				}
				w.WriteHeader(status)
				_, _ = io.WriteString(w, "contract")
			}))
			defer server.Close()

			body, err := contractpin.Fetch(context.Background(), server.URL, time.Millisecond)
			switch {
			case tc.wantErr == "" && (err != nil || string(body) != "contract"):
				t.Errorf("contractpin.Fetch = %q, %v, want the body", body, err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Errorf("contractpin.Fetch error = %v, want it to hold %q", err, tc.wantErr)
			}
			if got := int(requests.Load()); got != tc.requests {
				t.Errorf("requests = %d, want %d", got, tc.requests)
			}
		})
	}
}
