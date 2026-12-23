package polipage_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	polipage "github.com/poli-page/sdk-go"
	"github.com/poli-page/sdk-go/option"
)

func TestAuth_Whoami(t *testing.T) {
	t.Parallel()
	ptr := func(s string) *string { return &s }
	key := polipage.IdentityKey{
		ID: "key_1", Name: "Billing", Prefix: "pp_sandbox_", Preview: "pp_sandbox_3f9a...d7e8",
		CreatedAt: "2026-09-29T10:00:00.000Z",
	}
	usedKey := key
	usedKey.LastUsedAt = ptr("2026-12-18T09:00:00.000Z")
	org := polipage.IdentityOrg{ID: "org_1", Slug: "acme", Name: "Acme", Tier: "pro", LifecycleStatus: "active"}
	const (
		keyJSON = `"id":"key_1","name":"Billing","prefix":"pp_sandbox_","preview":"pp_sandbox_3f9a...d7e8","createdAt":"2026-09-29T10:00:00.000Z"`
		orgJSON = `"org":{"id":"org_1","slug":"acme","name":"Acme","tier":"pro","lifecycleStatus":"active"}`
	)

	for name, tc := range map[string]struct {
		body string
		want polipage.Identity
	}{
		"standard key, every nullable field null": {
			body: `{"auth":{"mode":"api-key","keyType":"standard","environment":"sandbox","role":null,"expiresAt":null,"projects":null,"serviceAccount":null},` +
				`"key":{` + keyJSON + `,"lastUsedAt":null},` + orgJSON + `,"user":null}`,
			want: polipage.Identity{
				Auth: polipage.IdentityAuth{Mode: "api-key", KeyType: "standard", Environment: "sandbox"},
				Key:  key,
				Org:  org,
			},
		},
		"service key restricted to projects": {
			body: `{"auth":{"mode":"api-key","keyType":"service","environment":"live","role":"editor","expiresAt":"2027-03-01T00:00:00.000Z","projects":["billing"],"serviceAccount":{"id":"sa_1","name":"CI"}},` +
				`"key":{` + keyJSON + `,"lastUsedAt":"2026-12-18T09:00:00.000Z"},` + orgJSON + `}`,
			want: polipage.Identity{
				Auth: polipage.IdentityAuth{
					Mode: "api-key", KeyType: "service", Environment: "live",
					Role: ptr("editor"), ExpiresAt: ptr("2027-03-01T00:00:00.000Z"),
					Projects:       []string{"billing"},
					ServiceAccount: &polipage.IdentityServiceAccount{ID: "sa_1", Name: "CI"},
				},
				Key: usedKey,
				Org: org,
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/me" {
					t.Errorf("request = %s %s, want GET /v1/me", r.Method, r.URL.Path)
				}
				if got := r.Header.Get("X-Trace"); got != "abc" {
					t.Errorf("X-Trace = %q, want the per-call header", got)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()

			got, err := newTestClient(t, server).Auth.Whoami(context.Background(), option.WithHeader("X-Trace", "abc"))
			if err != nil {
				t.Fatalf("Whoami err = %v", err)
			}
			if !reflect.DeepEqual(*got, tc.want) {
				t.Errorf("Whoami = %+v, want %+v", *got, tc.want)
			}
		})
	}
}
