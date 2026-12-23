// Command errors-type is the errors page snippet on the error type.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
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
	// snippet:start
	var perr *polipage.Error
	if errors.As(err, &perr) {
		fmt.Println(perr.Code, perr.StatusCode, perr.RequestID, perr.Message)
	}
	// snippet:end
	if err != nil {
		log.Fatal(err)
	}
}
