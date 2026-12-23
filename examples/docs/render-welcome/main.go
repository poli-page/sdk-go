// Command render-welcome is the example of the render input page.
// snippet:start
package main

import (
	"context"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	client := polipage.NewClient(option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")))

	if _, err := client.Render.PDF(context.Background(), polipage.RenderInput{
		Project:  "getting-started",
		Template: "welcome",
		Data:     map[string]any{"name": "SDK Demo"},
	}); err != nil {
		panic(err)
	}
}

// snippet:end
