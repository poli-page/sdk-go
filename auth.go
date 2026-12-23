package polipage

import (
	"context"

	"github.com/poli-page/sdk-go/internal/constants"
	"github.com/poli-page/sdk-go/option"
)

// Auth is the identity namespace exposed as client.Auth.
type Auth struct {
	client *Client
}

// Whoami returns who the client's API key is, and in which organization and
// environment. It is how a caller tells a standard key from a service key, and
// how a key restricted to some projects learns their slugs. An unknown or
// revoked key gets *Error{Code: ErrCodeInvalidAPIKey}, an expired one
// *Error{Code: ErrCodeAPIKeyExpired}.
//
// Spec §7.9.
func (a *Auth) Whoami(ctx context.Context, opts ...option.RequestOption) (*Identity, error) {
	per, err := resolvePerCall(opts)
	if err != nil {
		return nil, err
	}
	resp, err := a.client.get(ctx, constants.PathMe, per)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	var identity Identity
	if err := a.client.decodeJSON(resp, &identity); err != nil {
		return nil, err
	}
	return &identity, nil
}
