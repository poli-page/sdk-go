// Command quick-start-render-to-file is the example of the quick start page.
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

	if err := polipage.RenderToFile(
		context.Background(),
		client,
		polipage.RenderInput{
			Project:  "getting-started",
			Template: "welcome",
			Data:     map[string]any{"name": "SDK Demo"},
		},
		"./out/welcome.pdf",
	); err != nil {
		panic(err)
	}
}

// snippet:end
