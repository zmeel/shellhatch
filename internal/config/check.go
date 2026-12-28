package config

import (
	"net"
	"net/mail"
	"net/url"
	"strings"
)

// check compares the settings with each other and returns the host of the origin.
func (r *reader) check(loaded Config) string {
	host := r.originHost("SHELLHATCH_ORIGIN", loaded.Origin)
	r.originHost("SHELLHATCH_ACCESS_TEAM_DOMAIN", loaded.AccessTeamDomain)
	r.checkRPID(loaded.RPID, host)
	r.checkEmail(loaded.AccessEmail)
	r.checkSSHAddress(loaded.SSHAddress)
	if loaded.SessionIdle > loaded.SessionAbsolute {
		r.reject("SHELLHATCH_SESSION_IDLE", "must not be longer than SHELLHATCH_SESSION_ABSOLUTE")
	}
	return host
}

// originHost accepts only a bare https origin. Browsers send exactly that form,
// so anything else would never match and lock the user out.
func (r *reader) originHost(name, value string) string {
	if value == "" {
		return ""
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || value != "https://"+strings.ToLower(parsed.Host) {
		r.reject(name, "must look like https://name.example.com, in lower case and without a path")
		return ""
	}
	return parsed.Host
}

func (r *reader) checkRPID(rpID, host string) {
	if rpID == "" || host == "" {
		return
	}
	hostname, _, err := net.SplitHostPort(host)
	if err != nil {
		hostname = host
	}
	if hostname != rpID && !strings.HasSuffix(hostname, "."+rpID) {
		r.reject("SHELLHATCH_RP_ID", "must be the host of SHELLHATCH_ORIGIN or a parent domain of it")
	}
}

func (r *reader) checkEmail(email string) {
	if email == "" {
		return
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		r.reject("SHELLHATCH_ACCESS_EMAIL", "must be one plain email address")
	}
}

func (r *reader) checkSSHAddress(address string) {
	if address == "" {
		return
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" {
		r.reject("SHELLHATCH_SSH_ADDRESS", "must be a host and port, such as shellbox:2222")
	}
}
