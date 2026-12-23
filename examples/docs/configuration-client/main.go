// Command configuration-client is the example of the configuration page.
// snippet:start
package main

import (
	"log/slog"
	"os"
	"time"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	_ = polipage.NewClient(
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
		option.WithTimeout(30*time.Second),
		option.WithMaxRetries(3),
		option.WithRetryDelay(250*time.Millisecond),
		option.WithLogger(logger),
	)
}

// snippet:end
