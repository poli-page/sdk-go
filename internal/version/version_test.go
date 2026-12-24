package version_test

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/poli-page/sdk-go/internal/version"
)

// A commit of main installs as a dependency, so main reports the version it will be released as:
// the pinned API contract's major.minor, past the last release as soon as a change is unreleased.
func TestVersionIsTheNextRelease(t *testing.T) {
	declared := triple(t, "internal/version.Version", `^(\d+)\.(\d+)\.(\d+)`, version.Version)
	pinned := triple(t, "api-contract.pin", `^[0-9a-f]{40} v(\d+)\.(\d+)\.(\d+)`, read(t, "../../api-contract.pin"))
	if !slices.Equal(declared[:2], pinned[:2]) {
		t.Errorf("Version = %s, want the major.minor of the pinned API contract (%d.%d)", version.Version, pinned[0], pinned[1])
	}

	changelog := read(t, "../../CHANGELOG.md")
	released := triple(t, "CHANGELOG.md", `(?m)^## \[(\d+)\.(\d+)\.(\d+)\]`, changelog)
	_, unreleased, _ := strings.Cut(changelog, "## [Unreleased]")
	unreleased, _, _ = strings.Cut(unreleased, "\n## [")
	switch order := slices.Compare(declared, released); {
	case order < 0:
		t.Errorf("Version = %s is older than the last release %v", version.Version, released)
	case order == 0 && strings.TrimSpace(unreleased) != "":
		t.Errorf("Version = %s is already released and CHANGELOG.md has unreleased changes: bump it", version.Version)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// triple is the major, minor and patch the pattern's first match in text captures.
func triple(t *testing.T, name, pattern, text string) []int {
	t.Helper()
	match := regexp.MustCompile(pattern).FindStringSubmatch(text)
	if match == nil {
		t.Fatalf("%s: no version matching %s", name, pattern)
	}
	numbers := make([]int, 3)
	for i, digits := range match[1:] {
		n, err := strconv.Atoi(digits)
		if err != nil {
			t.Fatal(err)
		}
		numbers[i] = n
	}
	return numbers
}
