// Command readme-error-sentinels is the README snippet on the error sentinels.
package main

// snippet:start
import (
	"errors"
	"log"

	polipage "github.com/poli-page/sdk-go"
)

// snippet:end
import (
	"context"
	"os"

	"github.com/poli-page/sdk-go/option"
)

func refreshCredentials() error { return nil }

func queueForLater() error { return nil }

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx := context.Background()
	client := polipage.NewClient(option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")))
	in := polipage.RenderInput{Project: "billing", Template: "invoice", Data: map[string]any{}}

	// snippet:start
	pdf, err := client.Render.PDF(ctx, in)
	if err != nil {
		if errors.Is(err, polipage.ErrUnauthorized) { // MISSING_API_KEY, INVALID_API_KEY or API_KEY_EXPIRED
			return refreshCredentials()
		}

		var pErr *polipage.Error
		if errors.As(err, &pErr) {
			if pErr.IsRateLimitError() { // any 429: quota codes are never retried
				return queueForLater()
			}
			if pErr.IsValidationError() {
				log.Println("bad input:", pErr.Message)
			}
			if pErr.IsNetworkError() {
				log.Println("network/timeout")
			}
			log.Printf("code=%s status=%d requestId=%s\n", pErr.Code, pErr.StatusCode, pErr.RequestID)
		}
		return err
	}
	// snippet:end
	_ = pdf
	return nil
}
