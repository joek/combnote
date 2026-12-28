package config

import (
	"os"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	valid := map[string]string{
		"COMBNOTE_PUBLIC_URL":         "https://Bees.example.com/",
		"COMBNOTE_OIDC_ISSUER":        "https://login.example.com",
		"COMBNOTE_OIDC_CLIENT_ID":     "id",
		"COMBNOTE_OIDC_CLIENT_SECRET": "secret",
		"COMBNOTE_SUPER_ADMINS":       "a, b,",
	}
	c, err := load(func(k string) string { return valid[k] }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.PublicURL != "https://bees.example.com" || len(c.SuperAdmins) != 2 || !c.SecureCookies() || !c.APIDocs || !c.MCP || !c.OIDCLogout {
		t.Errorf("unexpected config: %+v", c)
	}

	for key, value := range map[string]string{
		"COMBNOTE_PUBLIC_URL":     "https://example.com/bees",
		"COMBNOTE_OIDC_CLIENT_ID": "",
		"COMBNOTE_SESSION_TTL":    "-1h",
		"COMBNOTE_API_DOCS":       "maybe",
		"COMBNOTE_MCP":            "maybe",
	} {
		_, err := load(func(k string) string {
			if k == key {
				return value
			}
			return valid[k]
		}, nil)
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s=%q: got error %v", key, value, err)
		}
	}
}

func TestSecretFile(t *testing.T) {
	files := map[string]string{"/run/secrets/a": "from file\n", "/run/secrets/empty": "\n"}
	readFile := func(path string) ([]byte, error) {
		if content, ok := files[path]; ok {
			return []byte(content), nil
		}
		return nil, os.ErrNotExist
	}
	for _, test := range []struct{ value, file, want, problem string }{
		{value: "direct", want: "direct"},
		{file: "/run/secrets/a", want: "from file"},
		{problem: "is required"},
		{value: "direct", file: "/run/secrets/a", problem: "not both"},
		{file: "/run/secrets/empty", problem: "is empty"},
		{file: "/run/secrets/missing", problem: "not exist"},
	} {
		got, err := secret("X", func(k string) string { return map[string]string{"X": test.value, "X_FILE": test.file}[k] }, readFile)
		if got != test.want || (err == nil) != (test.problem == "") || (err != nil && !strings.Contains(err.Error(), test.problem)) {
			t.Errorf("%+v: got %q, %v", test, got, err)
		}
	}
}
