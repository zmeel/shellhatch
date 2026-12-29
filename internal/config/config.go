// Package config reads the settings and refuses to continue when one of them is
// missing or unusable. A half-configured server could skip a login step.
package config

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"golang.org/x/crypto/ssh"
)

// Config holds all settings. None of them is a secret.
type Config struct {
	// Origin is the exact address in the browser, such as https://shell.example.com.
	Origin string
	// Host is the host part of Origin.
	Host string
	RPID string

	AccessTeamDomain string
	AccessAudience   string
	AccessEmail      string

	SSHAddress string
	SSHHostKey ssh.PublicKey

	SessionIdle     time.Duration
	SessionAbsolute time.Duration
	DetachTimeout   time.Duration
	MaxTerminals    int

	ListenAddress string
	DataDirectory string
	AdminSocket   string
}

// Load reads the settings through lookup, which is normally os.Getenv. It
// reports every problem at once, so that they can be fixed in one go.
func Load(lookup func(string) string) (Config, error) {
	reader := &reader{lookup: lookup}
	loaded := Config{
		Origin:           reader.required("SHELLHATCH_ORIGIN"),
		RPID:             reader.required("SHELLHATCH_RP_ID"),
		AccessTeamDomain: reader.required("SHELLHATCH_ACCESS_TEAM_DOMAIN"),
		AccessAudience:   reader.required("SHELLHATCH_ACCESS_AUDIENCE"),
		AccessEmail:      reader.required("SHELLHATCH_ACCESS_EMAIL"),
		SSHAddress:       reader.required("SHELLHATCH_SSH_ADDRESS"),
		SSHHostKey:       reader.hostKey("SHELLHATCH_SSH_HOST_KEY"),
	}
	reader.loadOptional(&loaded)
	loaded.Host = reader.check(loaded)
	return loaded, errors.Join(reader.problems...)
}

// AdminSocket is separate, because the commands need no other settings.
func AdminSocket(lookup func(string) string) string {
	if path := lookup("SHELLHATCH_ADMIN_SOCKET"); path != "" {
		return path
	}
	return "/run/shellhatch/admin.sock"
}

type reader struct {
	lookup   func(string) string
	problems []error
}

func (r *reader) loadOptional(loaded *Config) {
	loaded.SessionIdle = r.duration("SHELLHATCH_SESSION_IDLE", 30*time.Minute)
	loaded.SessionAbsolute = r.duration("SHELLHATCH_SESSION_ABSOLUTE", 12*time.Hour)
	loaded.DetachTimeout = r.duration("SHELLHATCH_DETACH_TIMEOUT", 15*time.Minute)
	loaded.MaxTerminals = r.count("SHELLHATCH_MAX_TERMINALS", 8)
	loaded.ListenAddress = r.optional("SHELLHATCH_LISTEN_ADDRESS", ":8080")
	loaded.DataDirectory = r.optional("SHELLHATCH_DATA_DIRECTORY", "/data")
	loaded.AdminSocket = AdminSocket(r.lookup)
}

func (r *reader) reject(name, problem string) {
	r.problems = append(r.problems, fmt.Errorf("%s %s", name, problem))
}

func (r *reader) required(name string) string {
	value := r.lookup(name)
	if value == "" {
		r.reject(name, "is not set")
	}
	return value
}

func (r *reader) optional(name, fallback string) string {
	if value := r.lookup(name); value != "" {
		return value
	}
	return fallback
}

func (r *reader) duration(name string, fallback time.Duration) time.Duration {
	value := r.lookup(name)
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed < time.Minute {
		r.reject(name, "must be a duration of at least one minute, such as 30m or 12h")
	}
	return parsed
}

func (r *reader) count(name string, fallback int) int {
	value := r.lookup(name)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 || parsed > 50 {
		r.reject(name, "must be a number from 1 to 50")
	}
	return parsed
}

func (r *reader) hostKey(name string) ssh.PublicKey {
	value := r.required(name)
	if value == "" {
		return nil
	}
	key, _, _, rest, err := ssh.ParseAuthorizedKey([]byte(value))
	if err != nil || len(rest) != 0 {
		r.reject(name, "must be one public key, such as: ssh-ed25519 AAAA…")
		return nil
	}
	return key
}
