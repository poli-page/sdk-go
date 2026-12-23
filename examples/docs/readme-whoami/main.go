// Command readme-whoami is the README snippet on who the API key is.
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
	// snippet:start
	identity, err := client.Auth.Whoami(ctx)
	if err != nil {
		return err
	}
	log.Printf("%s key of %s in %s", identity.Auth.KeyType, identity.Org.Name, identity.Auth.Environment)
	// snippet:end

	return nil
}
