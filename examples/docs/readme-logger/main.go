// Command readme-logger is the README snippet on the slog logger.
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

	// snippet:start
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	client := polipage.NewClient(
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
		option.WithLogger(logger),
	)
	// snippet:end
	in := polipage.RenderInput{Project: "billing", Template: "invoice", Data: map[string]any{}}
	_, err := client.Render.PDF(context.Background(), in)
	if err != nil {
		return err
	}
	return nil
}
