// Command retries-idempotency-key is the retries page snippet on a key of your own.
package main

import (
	"context"
	"log"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()
	client := polipage.NewClient(option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")))
	// snippet:start
	pdf, err := client.Render.PDF(ctx, polipage.RenderInput{
		Project:  "billing",
		Template: "invoice",
		Data:     map[string]any{"invoiceNumber": "INV-001"},
	}, option.WithIdempotencyKey("invoice-INV-001-v1"))
	// snippet:end
	_ = pdf
	return err
}
