// Command readme-idempotency is the README snippet on the Idempotency-Key.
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
	in := polipage.RenderInput{Project: "billing", Template: "invoice", Data: map[string]any{}}
	// snippet:start
	_, err := client.Render.PDF(ctx, in, option.WithIdempotencyKey("inv-INV-001"))
	// snippet:end
	if err != nil {
		return err
	}
	return nil
}
