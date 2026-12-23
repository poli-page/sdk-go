// Command readme-render-to-file is the README snippet on writing a PDF to disk.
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
	err := polipage.RenderToFile(ctx, client, polipage.RenderInput{
		Project:  "getting-started",
		Template: "welcome",
		Data:     map[string]any{"name": "SDK Demo"},
	}, "./welcome.pdf")
	// snippet:end
	if err != nil {
		return err
	}
	return nil
}
