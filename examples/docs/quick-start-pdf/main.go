// Command quick-start-pdf is the first render of the quick start page.
// snippet:start
package main

import (
	"context"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	client := polipage.NewClient(
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
	)

	pdf, err := client.Render.PDF(context.Background(), polipage.RenderInput{
		Project:  "getting-started",
		Template: "welcome",
		Data:     map[string]any{"name": "SDK Demo"},
	})
	if err != nil {
		panic(err)
	}
	_ = pdf // []byte — write to disk, return from a handler, upload to object storage.
}

// snippet:end
