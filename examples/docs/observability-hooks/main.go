// Command observability-hooks is the example of the observability page.
// snippet:start
package main

import (
	"log/slog"
	"os"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	_ = polipage.NewClient(
		option.WithAPIKey(os.Getenv("POLI_PAGE_API_KEY")),
		option.WithLogger(logger),
		option.WithOnRetry(func(e polipage.RetryEvent) {
			logger.Warn("polipage retry", "attempt", e.Attempt, "delay_ms", e.DelayMs)
		}),
		option.WithOnError(func(err error) {
			logger.Error("polipage failure", "err", err.Error())
		}),
	)
}

// snippet:end
