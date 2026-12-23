// Command readme-verify-file is the README snippet that verifies a PDF file.
package main

import (
	"context"
	"fmt"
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
	res, err := client.Documents.VerifyFile(ctx, "invoice.pdf")
	// snippet:end
	if err != nil {
		return err
	}
	// snippet:start
	for _, m := range res.Matches {
		fmt.Println(m.DocumentID, m.CreatedAt, m.State) // State: available, deleted or expired
	}
	// snippet:end

	return nil
}
