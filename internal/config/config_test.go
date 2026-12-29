package config

import (
	"strings"
	"testing"
	"time"
)

const testHostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl shellbox"

func validSettings() map[string]string {
	return map[string]string{
		"SHELLHATCH_ORIGIN":             "https://shell.example.com",
		"SHELLHATCH_RP_ID":              "shell.example.com",
		"SHELLHATCH_ACCESS_TEAM_DOMAIN": "https://team.cloudflareaccess.com",
		"SHELLHATCH_ACCESS_AUDIENCE":    "audience",
		"SHELLHATCH_ACCESS_EMAIL":       "me@example.com",
		"SHELLHATCH_SSH_ADDRESS":        "shellbox:2222",
		"SHELLHATCH_SSH_HOST_KEY":       testHostKey,
	}
}

func loadFrom(settings map[string]string) (Config, error) {
	return Load(func(name string) string { return settings[name] })
}

func TestValidSettingsWithDefaults(t *testing.T) {
	loaded, err := loadFrom(validSettings())
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Host != "shell.example.com" || loaded.SSHHostKey == nil {
		t.Errorf("host = %q, key = %v", loaded.Host, loaded.SSHHostKey)
	}
	if loaded.SessionIdle != 30*time.Minute || loaded.SessionAbsolute != 12*time.Hour {
		t.Errorf("session timeouts = %v, %v", loaded.SessionIdle, loaded.SessionAbsolute)
	}
	if loaded.DetachTimeout != 15*time.Minute || loaded.MaxTerminals != 8 {
		t.Errorf("terminal limits = %v, %d", loaded.DetachTimeout, loaded.MaxTerminals)
	}
}

// V-02: every required setting is really required.
func TestEveryMissingSettingIsRefused(t *testing.T) {
	for name := range validSettings() {
		settings := validSettings()
		delete(settings, name)
		if _, err := loadFrom(settings); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: error = %v", name, err)
		}
	}
}

var unusableSettings = map[string][]string{
	"SHELLHATCH_ORIGIN": {
		"http://shell.example.com", "https://shell.example.com/", "https://Shell.example.com",
		"shell.example.com", "https://", "https://user@shell.example.com",
	},
	"SHELLHATCH_RP_ID":              {"example.org", "hell.example.com", "other.example.com"},
	"SHELLHATCH_ACCESS_TEAM_DOMAIN": {"team", "http://team.cloudflareaccess.com"},
	"SHELLHATCH_ACCESS_EMAIL":       {"me", "Me <me@example.com>", "a@example.com, b@example.com"},
	"SHELLHATCH_SSH_ADDRESS":        {"shellbox", ":2222", "shellbox:"},
	"SHELLHATCH_SSH_HOST_KEY":       {"SHA256:abc", testHostKey + "\n" + testHostKey},
	"SHELLHATCH_SESSION_IDLE":       {"30", "0m", "-5m", "13h"},
	"SHELLHATCH_MAX_TERMINALS":      {"0", "many", "51"},
}

// V-02: unusable values stop the start instead of being ignored.
func TestUnusableSettingsAreRefused(t *testing.T) {
	for name, values := range unusableSettings {
		for _, value := range values {
			settings := validSettings()
			settings[name] = value
			if _, err := loadFrom(settings); err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("%s=%q: error = %v", name, value, err)
			}
		}
	}
}

func TestParentDomainIsAcceptedAsRPID(t *testing.T) {
	settings := validSettings()
	settings["SHELLHATCH_RP_ID"] = "example.com"
	if _, err := loadFrom(settings); err != nil {
		t.Error(err)
	}
}
