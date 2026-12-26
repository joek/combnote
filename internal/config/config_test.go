package config

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	valid := map[string]string{
		"BEEKEEPER_PUBLIC_URL":         "https://Bees.example.com/",
		"BEEKEEPER_OIDC_ISSUER":        "https://login.example.com",
		"BEEKEEPER_OIDC_CLIENT_ID":     "id",
		"BEEKEEPER_OIDC_CLIENT_SECRET": "secret",
		"BEEKEEPER_SUPER_ADMINS":       "a, b,",
	}
	c, err := load(func(k string) string { return valid[k] })
	if err != nil {
		t.Fatal(err)
	}
	if c.PublicURL != "https://bees.example.com" || len(c.SuperAdmins) != 2 || !c.SecureCookies() || !c.APIDocs || !c.OIDCLogout {
		t.Errorf("unexpected config: %+v", c)
	}

	for key, value := range map[string]string{
		"BEEKEEPER_PUBLIC_URL":     "https://example.com/bees",
		"BEEKEEPER_OIDC_CLIENT_ID": "",
		"BEEKEEPER_SESSION_TTL":    "-1h",
		"BEEKEEPER_API_DOCS":       "maybe",
	} {
		_, err := load(func(k string) string {
			if k == key {
				return value
			}
			return valid[k]
		})
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s=%q: got error %v", key, value, err)
		}
	}
}
