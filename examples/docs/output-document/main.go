// Command output-document is the output handling page snippet on Render.Document.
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
	doc, err := client.Render.Document(ctx, polipage.RenderInput{
		Project:  "billing",
		Template: "invoice",
		Data:     map[string]any{"invoiceNumber": "INV-001"},
	})
	if err != nil {
		return err
	}
	pdf, err := doc.DownloadPDF(ctx)
	// snippet:end
	_ = pdf
	if err != nil {
		return err
	}
	return nil
}
