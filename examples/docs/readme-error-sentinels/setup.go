package main

import (
	"context"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

// setup returns what the snippet takes as given. It has its own file so that the imports of
// main.go are exactly the ones the snippet shows.
func setup() (context.Context, *polipage.Client, polipage.RenderInput) {
	client := polipage.NewClient(option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")))
	in := polipage.RenderInput{Project: "billing", Template: "invoice", Data: map[string]any{}}
	return context.Background(), client, in
}
