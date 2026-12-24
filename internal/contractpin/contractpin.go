// Package contractpin reads api-contract.pin, which names the version of the
// Poli Page API contract the SDK is held to, and downloads that contract's
// files. The contract tests and the reference extractor share it.
package contractpin

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

var pinPattern = regexp.MustCompile(`^([0-9a-f]{40}) v`)

// Commit is the api-contract commit that api-contract.pin, in the repository
// at root, names.
func Commit(root string) (string, error) {
	pin, err := os.ReadFile(filepath.Join(root, "api-contract.pin"))
	if err != nil {
		return "", err
	}
	commit := pinPattern.FindSubmatch(pin)
	if commit == nil {
		return "", errors.New("api-contract.pin: the first line must be '<40-hex commit> vX.Y.Z'")
	}
	return string(commit[1]), nil
}
