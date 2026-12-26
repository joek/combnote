package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Identity is a user as reported by the OIDC provider.
type Identity struct {
	Issuer        string
	Subject       string
	Name          string
	Email         string // lower case, may be empty
	EmailVerified bool
}

// OIDC performs logins at an OpenID Connect provider.
type OIDC struct {
	issuer string
	oauth  oauth2.Config
	client *http.Client

	mu       sync.Mutex
	provider *oidc.Provider
}

func NewOIDC(issuer, clientID, clientSecret, redirectURL string) *OIDC {
	return &OIDC{
		issuer: issuer,
		client: &http.Client{Timeout: 10 * time.Second},
		oauth: oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
		},
	}
}

// connect reads the provider's configuration on first use, so that the server
// can start while the provider is down.
func (o *OIDC) connect() (*oidc.Provider, oauth2.Config, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider == nil {
		// The provider keeps this context for fetching keys later, so it must not
		// be the context of a request.
		p, err := oidc.NewProvider(oidc.ClientContext(context.Background(), o.client), o.issuer)
		if err != nil {
			return nil, oauth2.Config{}, fmt.Errorf("discover OIDC provider: %w", err)
		}
		o.provider = p
	}
	config := o.oauth
	config.Endpoint = o.provider.Endpoint()
	return o.provider, config, nil
}

// AuthURL returns the address of the provider's login page.
func (o *OIDC) AuthURL(state, nonce, verifier string) (string, error) {
	_, config, err := o.connect()
	if err != nil {
		return "", err
	}
	return config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), nil
}

// LogoutURL returns the address that ends the login at the provider and then leads
// to returnTo, or an empty string if the provider does not offer this or
// cannot be reached.
func (o *OIDC) LogoutURL(returnTo string) string {
	provider, _, err := o.connect()
	if err != nil {
		return ""
	}
	var metadata struct {
		EndSession string `json:"end_session_endpoint"`
	}
	if provider.Claims(&metadata) != nil || metadata.EndSession == "" {
		return ""
	}
	u, err := url.Parse(metadata.EndSession)
	if err != nil {
		return ""
	}
	query := u.Query()
	query.Set("client_id", o.oauth.ClientID)
	query.Set("post_logout_redirect_uri", returnTo)
	u.RawQuery = query.Encode()
	return u.String()
}

// Exchange redeems an authorization code and verifies the returned ID token.
func (o *OIDC) Exchange(ctx context.Context, code, nonce, verifier string) (Identity, error) {
	provider, config, err := o.connect()
	if err != nil {
		return Identity{}, err
	}
	ctx = oidc.ClientContext(ctx, o.client)
	token, err := config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("exchange code: %w", err)
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return Identity{}, errors.New("the provider returned no ID token")
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: config.ClientID}).Verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("verify ID token: %w", err)
	}
	if nonce == "" || idToken.Nonce != nonce {
		return Identity{}, errors.New("the ID token has the wrong nonce")
	}
	var c claims
	if err := idToken.Claims(&c); err != nil {
		return Identity{}, fmt.Errorf("read ID token: %w", err)
	}
	if c.Email == "" || c.displayName() == "" {
		// Some providers return profile data only from the userinfo endpoint.
		info, err := provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
		if err != nil {
			return Identity{}, fmt.Errorf("get user info: %w", err)
		}
		if info.Subject != idToken.Subject {
			return Identity{}, errors.New("the user info belongs to another user")
		}
		if err := info.Claims(&c); err != nil {
			return Identity{}, fmt.Errorf("read user info: %w", err)
		}
	}
	id := Identity{
		Issuer:        idToken.Issuer,
		Subject:       idToken.Subject,
		Name:          c.displayName(),
		Email:         NormalizeEmail(c.Email),
		EmailVerified: c.Email != "" && bool(c.EmailVerified),
	}
	if id.Name == "" {
		id.Name = id.Email
	}
	if id.Name == "" {
		id.Name = id.Subject
	}
	return id, nil
}

// NormalizeEmail returns the form in which email addresses are stored and compared.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

type claims struct {
	Name              string    `json:"name"`
	PreferredUsername string    `json:"preferred_username"`
	Email             string    `json:"email"`
	EmailVerified     looseBool `json:"email_verified"`
}

func (c claims) displayName() string {
	if name := strings.TrimSpace(c.Name); name != "" {
		return name
	}
	return strings.TrimSpace(c.PreferredUsername)
}

// looseBool also accepts "true", which some providers send for email_verified.
type looseBool bool

func (b *looseBool) UnmarshalJSON(data []byte) error {
	*b = string(data) == "true" || string(data) == `"true"`
	return nil
}
