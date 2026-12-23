// Command readme-stream is the README snippet on streaming a PDF.
package main

import (
	"context"
	"io"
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
	w := io.Discard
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

	// Pipe straight to an HTTP response, an S3 upload, a file — anything that
	// accepts io.Reader. Memory stays bounded regardless of document size.
	_, err = io.Copy(w, body)
	// snippet:end
	if err != nil {
		return err
	}
	return nil
}
