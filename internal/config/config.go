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
	MCP              bool // let AI tools connect
}

// SecureCookies reports whether cookies may only be sent over HTTPS.
func (c Config) SecureCookies() bool { return strings.HasPrefix(c.PublicURL, "https://") }

// Listen returns the listen address alone, for the healthcheck command.
func Listen() string { return withDefault(os.Getenv("COMBNOTE_LISTEN"), ":8080") }

func Load() (Config, error) { return load(os.Getenv, os.ReadFile) }

func load(getenv func(string) string, readFile func(string) ([]byte, error)) (Config, error) {
	var errs []error
	clientSecret, err := secret("COMBNOTE_OIDC_CLIENT_SECRET", getenv, readFile)
	if err != nil {
		errs = append(errs, err)
	}
	c := Config{
		Listen:           withDefault(getenv("COMBNOTE_LISTEN"), ":8080"),
		DataDir:          withDefault(getenv("COMBNOTE_DATA_DIR"), "data"),
		PublicURL:        strings.TrimSuffix(getenv("COMBNOTE_PUBLIC_URL"), "/"),
		OIDCIssuer:       getenv("COMBNOTE_OIDC_ISSUER"),
		OIDCClientID:     getenv("COMBNOTE_OIDC_CLIENT_ID"),
		OIDCClientSecret: clientSecret,
	}
	for name, value := range map[string]string{
		"COMBNOTE_PUBLIC_URL":     c.PublicURL,
		"COMBNOTE_OIDC_ISSUER":    c.OIDCIssuer,
		"COMBNOTE_OIDC_CLIENT_ID": c.OIDCClientID,
	} {
		if value == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
	}
	if c.PublicURL != "" {
		u, err := url.Parse(c.PublicURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			errs = append(errs, errors.New("COMBNOTE_PUBLIC_URL must look like https://bees.example.com, without a path"))
		} else {
			c.PublicURL = strings.ToLower(c.PublicURL) // browsers send the origin in lower case
		}
	}
	for s := range strings.SplitSeq(getenv("COMBNOTE_SUPER_ADMINS"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			c.SuperAdmins = append(c.SuperAdmins, s)
		}
	}
	ttl, err := time.ParseDuration(withDefault(getenv("COMBNOTE_SESSION_TTL"), "720h"))
	if err != nil || ttl <= 0 {
		errs = append(errs, errors.New("COMBNOTE_SESSION_TTL must be a positive duration such as 720h"))
	}
	c.SessionTTL = ttl
	c.APIDocs, err = strconv.ParseBool(withDefault(getenv("COMBNOTE_API_DOCS"), "true"))
	if err != nil {
		errs = append(errs, errors.New("COMBNOTE_API_DOCS must be true or false"))
	}
	c.MCP, err = strconv.ParseBool(withDefault(getenv("COMBNOTE_MCP"), "true"))
	if err != nil {
		errs = append(errs, errors.New("COMBNOTE_MCP must be true or false"))
	}
	c.OIDCLogout, err = strconv.ParseBool(withDefault(getenv("COMBNOTE_OIDC_LOGOUT"), "true"))
	if err != nil {
		errs = append(errs, errors.New("COMBNOTE_OIDC_LOGOUT must be true or false"))
	}
	return c, errors.Join(errs...)
}

// secret reads a required value from the variable itself or, preferably, from the file
// named in the variable with the suffix _FILE, as Docker secrets are provided.
func secret(name string, getenv func(string) string, readFile func(string) ([]byte, error)) (string, error) {
	value, path := getenv(name), getenv(name+"_FILE")
	if path == "" {
		if value == "" {
			return "", fmt.Errorf("%s_FILE or %s is required", name, name)
		}
		return value, nil
	}
	if value != "" {
		return "", fmt.Errorf("set either %s_FILE or %s, not both", name, name)
	}
	content, err := readFile(path)
	if err != nil {
		return "", fmt.Errorf("%s_FILE: %w", name, err)
	}
	if value = strings.TrimSpace(string(content)); value == "" {
		return "", fmt.Errorf("%s_FILE: %s is empty", name, path)
	}
	return value, nil
}

func withDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
