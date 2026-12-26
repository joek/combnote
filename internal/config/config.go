// Package config reads the server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Listen           string
	DataDir          string
	PublicURL        string // origin under which browsers reach the server, without trailing slash
	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret string
	SuperAdmins      []string // OIDC subjects
	SessionTTL       time.Duration
	OIDCLogout       bool // logging out also ends the login at the provider
	APIDocs          bool // serve Swagger UI
}

// SecureCookies reports whether cookies may only be sent over HTTPS.
func (c Config) SecureCookies() bool { return strings.HasPrefix(c.PublicURL, "https://") }

// Listen returns the listen address alone, for the healthcheck command.
func Listen() string { return withDefault(os.Getenv("BEEKEEPER_LISTEN"), ":8080") }

func Load() (Config, error) { return load(os.Getenv) }

func load(getenv func(string) string) (Config, error) {
	c := Config{
		Listen:           withDefault(getenv("BEEKEEPER_LISTEN"), ":8080"),
		DataDir:          withDefault(getenv("BEEKEEPER_DATA_DIR"), "data"),
		PublicURL:        strings.TrimSuffix(getenv("BEEKEEPER_PUBLIC_URL"), "/"),
		OIDCIssuer:       getenv("BEEKEEPER_OIDC_ISSUER"),
		OIDCClientID:     getenv("BEEKEEPER_OIDC_CLIENT_ID"),
		OIDCClientSecret: getenv("BEEKEEPER_OIDC_CLIENT_SECRET"),
	}
	var errs []error
	for name, value := range map[string]string{
		"BEEKEEPER_PUBLIC_URL":         c.PublicURL,
		"BEEKEEPER_OIDC_ISSUER":        c.OIDCIssuer,
		"BEEKEEPER_OIDC_CLIENT_ID":     c.OIDCClientID,
		"BEEKEEPER_OIDC_CLIENT_SECRET": c.OIDCClientSecret,
	} {
		if value == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
	}
	if c.PublicURL != "" {
		u, err := url.Parse(c.PublicURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			errs = append(errs, errors.New("BEEKEEPER_PUBLIC_URL must look like https://bees.example.com, without a path"))
		} else {
			c.PublicURL = strings.ToLower(c.PublicURL) // browsers send the origin in lower case
		}
	}
	for s := range strings.SplitSeq(getenv("BEEKEEPER_SUPER_ADMINS"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			c.SuperAdmins = append(c.SuperAdmins, s)
		}
	}
	ttl, err := time.ParseDuration(withDefault(getenv("BEEKEEPER_SESSION_TTL"), "720h"))
	if err != nil || ttl <= 0 {
		errs = append(errs, errors.New("BEEKEEPER_SESSION_TTL must be a positive duration such as 720h"))
	}
	c.SessionTTL = ttl
	c.APIDocs, err = strconv.ParseBool(withDefault(getenv("BEEKEEPER_API_DOCS"), "true"))
	if err != nil {
		errs = append(errs, errors.New("BEEKEEPER_API_DOCS must be true or false"))
	}
	c.OIDCLogout, err = strconv.ParseBool(withDefault(getenv("BEEKEEPER_OIDC_LOGOUT"), "true"))
	if err != nil {
		errs = append(errs, errors.New("BEEKEEPER_OIDC_LOGOUT must be true or false"))
	}
	return c, errors.Join(errs...)
}

func withDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
