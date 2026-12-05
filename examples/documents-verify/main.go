// Demonstrates: client.Documents.VerifyFile(ctx, path), VerifyBytes and Verify:
// find the documents Poli Page generated with a given PDF.
package main

import (
	"context"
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

	// The PDF is hashed on this machine and never uploaded.
	res, err := client.Documents.VerifyFile(ctx, "invoice.pdf")
	if err != nil {
		panic(err)
	}

	if len(res.Matches) == 0 {
		fmt.Println("Poli Page did not generate this PDF (or it is out of this key's scope).")
		return
	}
	for _, m := range res.Matches {
		fmt.Printf("Generated as document %s on %s (%s)\n", m.DocumentID, m.CreatedAt, m.State)
	}

	// With the bytes in memory, or a hash you already have:
	//   client.Documents.VerifyBytes(ctx, pdf)
	//   client.Documents.Verify(ctx, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad")
}
