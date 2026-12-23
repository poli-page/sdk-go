// Demonstrates: client.Render.Preview(ctx, in) — preview a render input as HTML, without storing or billing anything.
package main

import (
	"context"
	"fmt"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	client := polipage.NewClient(
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
	)

	preview, err := client.Render.Preview(context.Background(), polipage.RenderInput{
		Project:  "billing",
		Template: "invoice",
		Data:     map[string]any{"invoiceNumber": "INV-001", "total": 1280},
	})
	if err != nil {
		panic(err)
	}

	// preview.HTML is the paginated HTML of the published template for this
	// input — show it while a user types, then render the PDF once they're done.
	fmt.Printf("Preview: %d pages, HTML length %d\n", preview.PageCount, len(preview.HTML))
}
