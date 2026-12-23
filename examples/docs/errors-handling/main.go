// Command errors-handling is the example of the errors page.
// snippet:start
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	client := polipage.NewClient(option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")))

	_, err := client.Render.PDF(context.Background(), polipage.RenderInput{
		Project:  "billing",
		Template: "invoice",
		Data:     map[string]any{"invoiceNumber": "INV-001"},
	})
	if err != nil {
		var perr *polipage.Error
		if errors.As(err, &perr) {
			if perr.IsRateLimitError() {
				// RATE_LIMIT_EXCEEDED after the SDK's built-in retries, or
				// QUOTA_EXCEEDED / OVERAGE_CAP_EXCEEDED, which the SDK never
				// retries: queue the job for later, or report it as here.
				fmt.Fprintln(os.Stderr, "rate limited, try again later; request id:", perr.RequestID)
				os.Exit(1)
			}
			fmt.Println("code:", perr.Code, "request id:", perr.RequestID)
		}
		panic(err)
	}
}

// snippet:end
