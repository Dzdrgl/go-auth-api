package app

import (
	"strings"
	"testing"
)

func TestConfigValidate(t *testing.T) {
	secret := strings.Repeat("x", 32)
	good := Config{DatabaseURL: "postgres://", JWTSecret: secret, RefreshPepper: secret}
	if err := good.validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Config){
		"no database":   func(c *Config) { c.DatabaseURL = "" },
		"short secret":  func(c *Config) { c.JWTSecret = "short" },
		"short pepper":  func(c *Config) { c.RefreshPepper = "short" },
		"no S3 secrets": func(c *Config) { c.StorageEnabled = true },
	} {
		c := good
		change(&c)
		if c.validate() == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
