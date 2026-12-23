// Command readme-cancellation is the README snippet on cancelling a render.
package main

import (
	"context"
	"log"
	"os"
	"time"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	client := polipage.NewClient(option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")))
	in := polipage.RenderInput{Project: "billing", Template: "invoice", Data: map[string]any{}}
	// snippet:start
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pdf, err := client.Render.PDF(ctx, in)
	// snippet:end
	_ = pdf
	if err != nil {
		return err
	}
	return nil
}
