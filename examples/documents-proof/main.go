// Demonstrates: client.Documents.Proof(ctx, id): fetch the integrity proof of a stored document.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	ctx := context.Background()
	client := polipage.NewClient(
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
	)

	res, err := client.Documents.Proof(ctx, "doc_abc123")
	if errors.Is(err, polipage.ErrProofNotAvailable) {
		fmt.Println("This document has no recorded hash: there is no proof.")
		return
	}
	if err != nil {
		panic(err)
	}

	// The proof is also valid after the document is deleted or has expired:
	// Document.State says which.
	fmt.Printf("PDF SHA-256: %s (document %s)\n", res.Proof.Hashes.PdfSha256, res.Proof.Document.State)

	// JWS is the same proof signed by Poli Page (ES256). The SDK does not
	// verify it: use a JOSE library with the keys of /.well-known/jwks.json.
	fmt.Printf("Signed proof: %s\n", res.JWS)
}
