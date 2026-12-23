// Command output-render-to-file is the output handling page snippet on RenderToFile.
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
	err := polipage.RenderToFile(
		ctx,
		client,
		polipage.RenderInput{Project: "billing", Template: "invoice", Data: map[string]any{}},
		"./out.pdf",
	)
	// snippet:end
	if err != nil {
		return err
	}
	return nil
}
