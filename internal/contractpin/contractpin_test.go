package contractpin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommit(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	tests := []struct{ name, pin, want, wantErr string }{
		{"commit and version", sha + " v1.2.3\n", sha, ""},
		{"short commit", "0123456 v1.2.3\n", "", "api-contract.pin: the first line must be"},
		{"no version", sha + "\n", "", "api-contract.pin: the first line must be"},
		{"no file", "", "", "api-contract.pin"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if tt.pin != "" {
				if err := os.WriteFile(filepath.Join(root, "api-contract.pin"), []byte(tt.pin), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := Commit(root)
			if got != tt.want {
				t.Errorf("commit = %q, want %q", got, tt.want)
			}
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}
