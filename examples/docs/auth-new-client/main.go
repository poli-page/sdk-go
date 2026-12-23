// Command auth-new-client is the authentication page snippet that passes the API key.
package main

import (
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	// snippet:start
	client := polipage.NewClient(
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
	)
	// snippet:end
	_ = client
}
