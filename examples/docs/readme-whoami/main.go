// Command readme-whoami is the README snippet on who the API key is.
package main

import (
	"context"
	"log"
	"log/slog"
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
	// snippet:start
	identity, err := client.Auth.Whoami(ctx)
	if err != nil {
		return err
	}
	slog.Info("API key", "type", identity.Auth.KeyType, "org", identity.Org.Name, "environment", identity.Auth.Environment)
	// snippet:end

	return nil
}
