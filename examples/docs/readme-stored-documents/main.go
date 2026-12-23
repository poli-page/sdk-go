// Command readme-stored-documents is the README snippet on stored documents.
package main

import (
	"context"
	"log"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

// invoiceTable stands for your database.
type invoiceTable struct{}

func (invoiceTable) Update(_, _ string) error { return nil }

var db struct{ Invoices invoiceTable }

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()
	client := polipage.NewClient(option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")))
	// snippet:start
	// 1. Render and store
	doc, err := client.Render.Document(ctx, polipage.RenderInput{
		Project:  "billing",
		Template: "invoice",
		Data:     map[string]any{"invoiceNumber": "INV-001"},
		Metadata: polipage.RenderMetadata{"customerId": "cust_123"}, // your own audit data
	})
	// doc.DocumentID, doc.Environment, doc.PageCount, doc.SizeBytes, doc.PresignedPDFURL, doc.Metadata, ...
	// snippet:end
	if err != nil {
		return err
	}
	// snippet:start

	// 2. Save doc.DocumentID in your database
	_ = db.Invoices.Update("INV-001", doc.DocumentID)

	// 3. Later, fetch a fresh presigned URL + download
	fresh, err := client.Documents.Get(ctx, doc.DocumentID)
	// snippet:end
	if err != nil {
		return err
	}
	// snippet:start
	pdf, err := fresh.DownloadPDF(ctx)
	// snippet:end
	if err != nil {
		return err
	}
	// snippet:start

	// 4. Generate thumbnails
	thumbs, err := client.Documents.Thumbnails(ctx, doc.DocumentID, polipage.ThumbnailOptions{
		Width:  320,
		Format: polipage.ThumbnailFormatPNG,
	})
	// snippet:end
	if err != nil {
		return err
	}
	// snippet:start

	// 5. When done, soft-delete (deleting it again also succeeds)
	err = client.Documents.Delete(ctx, doc.DocumentID)
	// snippet:end
	_, _ = pdf, thumbs
	if err != nil {
		return err
	}
	return nil
}
