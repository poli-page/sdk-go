// Command readme-concurrency is the README snippet on sharing a client across goroutines.
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"sync"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

// Invoice stands for your own type.
type Invoice struct{ Number string }

// Data fills the invoice template.
func (i Invoice) Data() map[string]any { return map[string]any{"invoiceNumber": i.Number} }

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()
	client := polipage.NewClient(option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")))
	invoices := []Invoice{{Number: "INV-001"}, {Number: "INV-002"}}
	// snippet:start
	var wg sync.WaitGroup
	results := make([]*polipage.DocumentDescriptor, len(invoices))
	errs := make([]error, len(invoices))
	for i, inv := range invoices {
		wg.Add(1)
		go func(i int, inv Invoice) {
			defer wg.Done()
			results[i], errs[i] = client.Render.Document(ctx, polipage.RenderInput{
				Project:  "billing",
				Template: "invoice",
				Data:     inv.Data(),
			})
		}(i, inv)
	}
	wg.Wait()
	// snippet:end
	_ = results
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return nil
}
