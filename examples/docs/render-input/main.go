// Command render-input is the render input page snippet on the fields of RenderInput.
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
		Project:     "billing",
		Template:    "invoice",
		Data:        map[string]any{"invoiceNumber": "INV-001", "total": 1280},
		Format:      polipage.PageFormatA4,
		Orientation: polipage.OrientationPortrait,
	})
	// snippet:end
	_ = pdf
	if err != nil {
		return err
	}
	return nil
}
