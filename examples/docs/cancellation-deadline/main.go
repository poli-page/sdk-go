// Command cancellation-deadline is the example of the cancellation page.
// snippet:start
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	client := polipage.NewClient(option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err := client.Render.PDF(ctx, polipage.RenderInput{
		Project:  "billing",
		Template: "invoice",
		Data:     map[string]any{"invoiceNumber": "INV-001"},
	})
	switch {
	case errors.Is(err, context.DeadlineExceeded): // while rendering or while downloading the PDF
		log.Println("timeout")
	case err != nil:
		panic(err)
	}
}

// snippet:end
