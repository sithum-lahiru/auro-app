// Package azurevm gets tokens from an Azure VM's instance metadata service, for a
// user-assigned managed identity. It is the only package that knows that service
// (ADR-009), and it uses net/http alone, with no Azure SDK. It is a client of the
// metadata service, so it is one of the named exceptions to the net/http rule
// (ADR-028).
package azurevm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// Endpoint is the metadata service's token address on every Azure VM.
const Endpoint = "http://169.254.169.254/metadata/identity/oauth2/token"

// tokenExchange is the audience a federated credential on an Entra app trusts.
const tokenExchange = "api://AzureADTokenExchange"

// maxBody bounds what is read of an answer. A token answer is a few KiB.
const maxBody = 64 << 10

// Identity is one user-assigned identity on this VM, by its client ID.
type Identity struct {
	endpoint string
	clientID string
	client   *http.Client
}

// New is that identity on this VM. NewAt asks another endpoint, for tests.
func New(clientID string) *Identity { return NewAt(Endpoint, clientID) }

// NewAt is the identity clientID, asking endpoint for its tokens. The client
// ignores every proxy variable, so a token can't be sent off the VM through one,
// and follows no redirect.
func NewAt(endpoint, clientID string) *Identity {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &Identity{
		endpoint: endpoint,
		clientID: clientID,
		client: &http.Client{
			Transport:     transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// StatusError is an answer other than 200, by status only, never by body.
type StatusError struct{ Status int }

func (e StatusError) Error() string {
	return fmt.Sprintf("azurevm: the metadata service answered %d", e.Status)
}

// HTTPStatus is the status, for identity.Logged.
func (e StatusError) HTTPStatus() int { return e.Status }

// Assertion is a token for api://AzureADTokenExchange, the audience a federated
// credential on an Entra app trusts. ctx bounds the call. No error holds any part
// of an answer's body.
func (i *Identity) Assertion(ctx context.Context) (string, error) {
	u, err := url.Parse(i.endpoint)
	if err != nil {
		return "", errors.New("azurevm: the metadata endpoint is not a URL")
	}
	u.RawQuery = url.Values{
		"api-version": {"2018-02-01"},
		"resource":    {tokenExchange},
		"client_id":   {i.clientID},
	}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", fmt.Errorf("azurevm: %w", err)
	}
	req.Header.Set("Metadata", "true")

	resp, err := i.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("azurevm: ask the metadata service: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", StatusError{Status: resp.StatusCode}
	}
	var answer struct {
		AccessToken string `json:"access_token"`
	}
	// The decoder's error can quote the body, so it isn't passed on.
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&answer); err != nil {
		return "", errors.New("azurevm: the metadata service answered 200 with a body that isn't a token")
	}
	if answer.AccessToken == "" {
		return "", errors.New("azurevm: the metadata service answered 200 with no access_token")
	}
	return answer.AccessToken, nil
}
