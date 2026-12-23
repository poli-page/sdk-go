// Command readme-hooks is the README snippet on the retry and error hooks.
package main

import (
	"context"
	"log"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

// counter and reporter stand for your metrics and error-tracking clients.
type counter struct{}

func (counter) Counter(string) counter { return counter{} }

func (counter) With(string, int) counter { return counter{} }

func (counter) Inc() {}

type reporter struct{}

func (reporter) CaptureException(error) {}

var (
	metrics counter
	sentry  reporter
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {

	// snippet:start
	client := polipage.NewClient(
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
		option.WithOnRetry(func(e polipage.RetryEvent) {
			metrics.Counter("poli.retry").With("attempt", e.Attempt).Inc()
		}),
		option.WithOnError(func(err error) {
			sentry.CaptureException(err)
		}),
	)
	// snippet:end
	in := polipage.RenderInput{Project: "billing", Template: "invoice", Data: map[string]any{}}
	_, err := client.Render.PDF(context.Background(), in)
	if err != nil {
		return err
	}
	return nil
}
