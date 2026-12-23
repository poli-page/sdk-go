// Command readme-middleware is the README snippet on an http.RoundTripper middleware.
package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

// snippet:start
type tracingTransport struct {
	base http.RoundTripper
}

func (t *tracingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	slog.Info("poli page call", "method", req.Method, "path", req.URL.Path, "status", resp.StatusCode, "duration", time.Since(start))
	return resp, nil
}

// snippet:end

func main() {
	// snippet:start
	client := polipage.NewClient(
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
		option.WithHTTPClient(&http.Client{
			Transport: &tracingTransport{base: http.DefaultTransport},
		}),
	)
	// snippet:end
	in := polipage.RenderInput{Project: "billing", Template: "invoice", Data: map[string]any{}}
	if _, err := client.Render.PDF(context.Background(), in); err != nil {
		log.Fatal(err)
	}
}
