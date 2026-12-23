// Command readme-preview is the README snippet on previewing a render input.
package main

import (
	"context"
	"fmt"
	"io"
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
	w := io.Discard
	in := polipage.RenderInput{Project: "billing", Template: "invoice", Data: map[string]any{}}
	// snippet:start
	preview, err := client.Render.Preview(ctx, in)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprint(w, preview.HTML)
	// snippet:end

	return nil
}
