// Command readme-error-codes is the README snippet that branches on the codes of a failed render.
package main

import (
	"context"
	"errors"
	"log"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func showBanner(message string) error { return errors.New(message) }

func show404() error { return errors.New("not found") }

func show410() error { return errors.New("gone") }

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()
	client := polipage.NewClient(option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")))
	in := polipage.RenderInput{Project: "billing", Template: "invoice", Data: map[string]any{}}
	_, err := client.Render.PDF(ctx, in)
	// snippet:start
	var pErr *polipage.Error
	if errors.As(err, &pErr) {
		switch pErr.Code {
		case polipage.ErrCodeProjectNotFound:
			return showBanner("No project matches this slug: check it, or whether the project was renamed or deleted.")
		case polipage.ErrCodeProjectNotInEnvironment:
			return showBanner("The project is not published in this key's environment.")
		case polipage.ErrCodeTemplateNotFound:
			return show404()
		case polipage.ErrCodeOrganizationPaymentGrace:
			return showBanner("Billing is past due.")
		case polipage.ErrCodeOrganizationCancelled:
			return showBanner("Subscription cancelled — service is read-only.")
		case polipage.ErrCodeDocumentGone:
			return show410() // the document was deleted or has expired
		}
	}
	// snippet:end
	if err != nil {
		return err
	}
	return nil
}
