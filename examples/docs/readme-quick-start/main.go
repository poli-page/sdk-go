// Command readme-quick-start is the README's quick start.
// snippet:start
package main

import (
	"context"
	"log"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	client := polipage.NewClient(option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")))

	pdf, err := client.Render.PDF(context.Background(), polipage.RenderInput{
		Project:  "getting-started",
		Template: "welcome",
		Data:     map[string]any{"name": "SDK Demo"},
	})
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("welcome.pdf", pdf, 0o644); err != nil {
		log.Fatal(err)
	}
}

// snippet:end
