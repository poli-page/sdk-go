// Demonstrates: client.Auth.Whoami(ctx) — say who the API key is, and in which organization and environment.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	client := polipage.NewClient(
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
	)

	identity, err := client.Auth.Whoami(context.Background())
	if err != nil {
		panic(err)
	}

	fmt.Printf("%s key %q of %s, environment %s\n",
		identity.Auth.KeyType, identity.Key.Name, identity.Org.Name, identity.Auth.Environment)

	// Projects is nil when the key reaches every project.
	if identity.Auth.Projects != nil {
		fmt.Printf("Restricted to: %s\n", strings.Join(identity.Auth.Projects, ", "))
	}
}
