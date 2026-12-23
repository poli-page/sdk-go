// Command readme-proof is the README snippet on the proof of a document.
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
	doc := polipage.DocumentDescriptor{DocumentID: "doc_abc123"}
	// snippet:start
	res, err := client.Documents.Proof(ctx, doc.DocumentID)
	// res.Proof.Hashes.PdfSha256, res.Proof.Document.State, res.JWS
	// snippet:end
	_ = res
	if err != nil {
		return err
	}
	return nil
}
