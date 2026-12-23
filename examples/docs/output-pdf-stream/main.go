// Command output-pdf-stream is the output handling page snippet on Render.PDFStream.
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
	body, err := client.Render.PDFStream(ctx, polipage.RenderInput{
		Project:  "billing",
		Template: "invoice",
		Data:     map[string]any{"invoiceNumber": "INV-001"},
	})
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	// io.Copy(w, body) — pipe to an HTTP response, an S3 upload, or any io.Writer.
	// snippet:end

	return nil
}
