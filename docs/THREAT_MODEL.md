# ShellHatch threat model

| | |
|---|---|
| Status | **Approved on 2026-12-28**, including the shell box and all accepted risks in section 10. Mitigations and tests are built step by step; see the [implementation plan](IMPLEMENTATION_PLAN.md). |
| Last changed | 2027-01-01 |
| Update when | A route, dependency, trust boundary, timeout, stored value or login step changes. The same commit must update this file. |

ShellHatch puts a **shell box** behind a web page. The shell box is a small Linux
container with a complete shell. From there the user connects with `ssh` to other
servers, and maybe to the host itself. So **a hijacked terminal exposes every server
that has an open connection**, and every password typed in it afterwards. That
drives every "High" impact rating below.

There are two containers, because their needs are opposite. The shell must run
anything the user types. The login must run nothing but ShellHatch.

"The host" is the Linux machine that runs both containers and `cloudflared`.

## 1. Scope

**In scope:** the ShellHatch server, its web frontend, the shell box, both
container images and the compose file, the build pipeline, and how they use
Cloudflare Access, cloudflared, WebAuthn and SSH.

**Out of scope:** security of the host system (such as DSM) itself, of the other servers, of Cloudflare's
own systems, and of Bitwarden. We rely on them. What happens when one of them fails is covered as a
threat or accepted risk.

There is exactly one user. "The user" and "the operator" are the same person.

## 2. Assets

| ID | Asset | Needs |
|---|---|---|
| A1 | The shell in the shell box, and the SSH connections opened from it | Confidentiality, integrity |
| A2 | Shell box password, and passwords for other servers typed in the terminal | Confidentiality |
| A3 | Keystrokes and terminal output | Confidentiality, integrity |
| A4 | ShellHatch session cookie | Confidentiality |
| A5 | Cloudflare Access token | Confidentiality |
| A6 | Passkey private key (held by Bitwarden, never by ShellHatch) | Confidentiality |
| A7 | Stored passkey record (a public key, not a secret) | **Integrity**: replacing it is a takeover |
| A8 | Setup code | Confidentiality, for 15 minutes |
| A9 | Configuration, including the pinned host key of the shell box | Integrity |
| A10 | Source code, dependencies and container image | Integrity |
| A11 | Login log | Integrity, no secrets inside |
| A12 | Availability of ShellHatch, the shell box and the host | Availability |
| A13 | Home folder in the shell box: known servers, history, files | Confidentiality, integrity |
| A14 | Shell box login data: password hash and host key | Integrity, confidentiality |

## 3. Attackers

| Attacker | Starts with |
|---|---|
| Internet stranger | The public hostname |
| Access thief | A stolen Access token, or control of the user's mailbox or identity provider |
| Cookie thief | Access token **and** ShellHatch cookie, for example from an infostealer |
| Malicious website | A tab in the user's browser |
| Person at the desk | An unlocked, unattended client PC |
| LAN attacker | A device on the same network as the host |
| Hostile content | Control over bytes the terminal prints, or over text the user copies |
| Hostile program | Code that the user runs in the shell box, knowingly or not |
| Supply chain attacker | A dependency, base image, Debian package, CI action or registry account |

## 4. Data flow and trust boundaries

```mermaid
flowchart LR
  subgraph TB1["TB1: client device"]
    Browser["Browser<br/>login page, xterm.js"]
    Vault["Bitwarden<br/>on this PC, or on a phone via QR"]
  end
  subgraph TB2["TB2: Cloudflare (ends TLS, sees plaintext)"]
    Access["Cloudflare Access"]
  end
  subgraph NAS["Host, such as a Synology NAS"]
    Tunnel["cloudflared<br/>native process"]
    Operator["Operator<br/>docker exec as root"]
    subgraph TB4["TB4: ShellHatch container, no shell"]
      Http["HTTP and WebSocket"]
      Sessions["Sessions, setup code hash, scrollback<br/>memory only"]
      Terminals["Terminal manager and SSH client"]
      Admin["Admin socket<br/>tmpfs, mode 0600"]
    end
    Volume[("Volume<br/>passkey record")]
    subgraph TB7["TB7: shell box container"]
      Sshd["sshd<br/>non-root"]
      Shell["Shell and ssh"]
    end
    LoginData[("Volume, read-only for the shell<br/>password hash, host key")]
    Home[("Volume<br/>home folder")]
  end
  Keys["Access signing keys"]
  Servers["Other servers<br/>and the host itself"]

  Vault -- "F1 WebAuthn" --> Browser
  Browser -- "F2 HTTPS, WSS" --> Access
  Access -- "F3 tunnel + signed JWT" --> Tunnel
  Tunnel -- "F4 HTTP to 127.0.0.1" --> Http
  Http --> Sessions
  Http -- "F5 keystrokes, output" --> Terminals
  Terminals -- "F6 SSH on an internal network,<br/>pinned host key" --> Sshd
  Sshd --> Shell
  Http -- "F7 read, replace" --> Volume
  Operator -- "F8 setup-code command" --> Admin
  Admin --> Sessions
  Http -- "F9 HTTPS" --> Keys
  Shell -- "F10 SSH" --> Servers
  Shell --> Home
  Sshd -- "read only" --> LoginData
  Operator -- "F11 setup-login command" --> LoginData
```

| Boundary | What crosses it | Why it matters |
|---|---|---|
| TB1 client device to internet | F2 | Everything the browser sends is attacker-controlled until verified. |
| TB2 Cloudflare | F2, F3 | Cloudflare ends TLS. It can read and change all traffic, **including every password typed in the terminal** (R-01). |
| TB3 loopback to container | F4 | Plain HTTP. Any local process can connect, and on Synology's Docker possibly the LAN too (T-13). |
| TB4 ShellHatch to its surroundings | F6, F7, F8 | The shell box is identified only by its pinned key. |
| TB5 terminal output to browser | F5 | Output is untrusted data that a complex parser interprets. |
| TB6 source code to images, built on the host | – | Whatever is built is what gets full trust. |
| TB7 shell box to its surroundings | F6, F10, F11 | It runs whatever the user starts, so nothing inside it is trusted by ShellHatch. |

The shell box login travels F2 → F3 → F4 → F5 → F6. It is never written anywhere
on that path. Passwords for other servers are ordinary keystrokes on that same
path, and continue over F10 inside SSH.

## 5. Entry points

"Access" means a valid Cloudflare Access JWT. It is required on **every** row
that is reachable over HTTP, without exception.

| ID | Entry point | Requires |
|---|---|---|
| E1 | `GET /login`, `GET /setup`, `/assets/public/*`, `GET /api/session` | Access |
| E2 | `POST /api/login/*` | Access, Origin |
| E3 | `POST /api/setup/*` | Access, Origin, setup code (later its one-time ticket) |
| E4 | `GET /`, `/assets/app/*`, `GET /api/terminals` | Access, session |
| E5 | `POST /api/heartbeat`, `POST /api/logout` | Access, session, Origin |
| E6 | `GET /ws/terminal` (WebSocket upgrade) | Access, session, Origin. For a running terminal also ownership and a reconnect key or passkey ticket (M-34) |
| E7 | Admin socket: `shellhatch setup-code`, `shellhatch healthcheck` | Root on the host, through `docker exec`. The shell box cannot reach it. |
| E8 | Environment variables, compose file and source code on the host | Root on the host, and whoever can write to that shared folder. Only root can read `.env`, once the installation is followed. |
| E9 | Bytes received from the shell box | Pinned host key |
| E10 | `POST /api/confirm/*` (passkey check before opening a running terminal) | Access, session, Origin |
| E11 | SSH port of the shell box | Only on the internal network with ShellHatch; username and password |
| E12 | `setup-login` in the shell box: sets username, password and host key | Root on the host, through `docker exec` or `docker run` |

There is no HTTP health endpoint, because it would need an exception to the
"Access on every request" rule. The container health check uses E7.

## 6. Facts the design depends on

Checked on 2026-12-28. "Unconfirmed" items must be settled at the step named in
the [implementation plan](IMPLEMENTATION_PLAN.md).

| ID | Fact | Status | Consequence |
|---|---|---|---|
| F-1 | Docker older than 28.0.0 lets hosts on the same network segment reach ports published on `127.0.0.1` ([Docker docs](https://docs.docker.com/engine/network/port-publishing/)). The newest Container Manager version found is 24.0.2 ([release notes](https://www.synology.com/en-us/releaseNote/ContainerManager)). | Documented. On a Synology NAS, a phone on the same network got no connection. That does not rule out an attacker who sends specially routed packets. | Loopback publishing is a layer, not a wall. The JWT check must hold on its own. |
| F-2 | Service tokens produce valid Access JWTs with no `email` and an empty `sub` ([Cloudflare docs](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/authorization-cookie/application-token/)). | Documented | A missing email is a refusal, never a pass. |
| F-3 | Access rotates signing keys every 6 weeks by default and keeps the old one valid for 7 days. | Documented | Keys are fetched and refreshed, never hard-coded. |
| F-4 | Cloudflare documents no way for an origin to learn that an unexpired JWT was revoked. | Inferred from the docs | Needs the heartbeat lease (M-07). |
| F-5 | go-oidc fetches the signing keys again for every token it cannot verify, with no rate limit. | Read in source, v3.22.0 | Junk tokens could trigger endless outbound requests. M-04 limits them. |
| F-6 | xterm.js 6.0.0 needs inline styles. Under a strict CSP it loses its colours and layout. Setting a nonce on its `<style>` elements and routing its `style` attributes through the CSSOM fixes this with **zero** CSP violations. | Tested in Chromium, Firefox and WebKit (the engine of Safari) | No `unsafe-inline` needed. CI repeats the test. |
| F-7 | xterm.js does **not** remove an end-of-paste marker (`ESC[201~`) from pasted text. | Tested | A poisoned clipboard could run commands. M-17 prevents it. |
| F-8 | xterm.js answers terminal queries found in its input, so replaying old output makes it "type" into the shell. | Tested | Replies are discarded during replay (M-16). |
| F-9 | Whether the Bitwarden extension really asks for a PIN, biometric or master password when a site requires user verification and the vault is already unlocked. Its [developer docs](https://contributing.bitwarden.com/architecture/deep-dives/passkeys/implementations/provider/browser-extension) say user verification is "not yet fully" supported; forum reports conflict. | **Confirmed by the user:** with an unlocked vault, one click was enough. With *master password re-prompt* on the item, Bitwarden does ask for the master password. | Without the re-prompt, an unlocked vault is enough for the passkey step (T-11, R-07). ShellHatch cannot see whether it is on, so it stays on the operator checklist (M-32). |
| F-10 | A CPU limit in compose can fail on DSM kernels ("NanoCPUs can not be set"), while a memory limit works. Reported by users. | CPU limit unconfirmed. On a Synology NAS the kernel ignores `pids_limit`; Docker warns about it. No warning about the memory limit. | No CPU limit by default. A `nproc` limit replaces `pids_limit` there for the shell box. The kernel counts it per user ID over all containers, so the shell box has an ID that nothing else uses (28722). ShellHatch has no such limit: it runs one fixed program and no commands of the user. |
| F-11 | By default, OpenSSH in Debian 13 blocks an address after repeated failed logins. All ShellHatch logins share one address. With that setting off, the right password still worked after 12 wrong ones. | Tested in a prototype | Off in the shell box. M-25 does the limiting. |
| F-12 | Signing in on a PC by scanning a QR code with a phone that uses Bitwarden works on Android 14+, by user reports. No confirmation found for iPhone. | **Unconfirmed** | Test with your phone. Needs Bluetooth on both devices. |
| F-13 | Standard OpenSSH works in a container that is non-root, read-only, without any capability and with `no-new-privileges`. The home folder is writable; system files, password hash and host key are not. Without a configured login, sshd refuses to start. | Tested with the real containers on Docker 20.10.23, 24.0.2 and 29, and in use on a Synology NAS | The shell box follows the same container rules as ShellHatch. |
| F-14 | That prototype is a complete shell: Ctrl+C, job control, tab completion, resizing, tmux, editors, and `ssh` to another server. bash 5.2 has bracketed paste on by default, and pasted lines waited for Enter. | Tested in the prototype | R-06 no longer applies to the shell box itself. |
| F-15 | GitHub offers signed build attestations for private repositories only with [Enterprise Cloud](https://docs.github.com/en/enterprise-cloud@latest/actions/concepts/security/artifact-attestations). | Documented | M-31 relies on pinned hashes, not on attestations. |
| F-16 | Both images build with Docker 20.10.23 and 24.0.2, with Compose 2.9.0 and 2.20.1, and also without BuildKit. File permissions of the unpacked source do not matter. | Tested on those versions, and built on a Synology NAS | The host can build its own images. The Dockerfiles avoid newer options. |

## 7. Threats

**Likelihood** and **impact** are Low (L), Medium (M) or High (H), rated *before*
mitigation. **Left** is the risk that remains once the mitigations work.

STRIDE: **S**poofing, **T**ampering, **R**epudiation, **I**nformation disclosure,
**D**enial of service, **E**levation of privilege.

### Cloudflare Access and sessions

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-01 | S, E | **Bypass of Cloudflare Access**: a request reaches ShellHatch directly, or an Access policy is wrong or removed. | M | H | M-01, M-02, M-03, M-27 | V-01, V-02, V-03 | L |
| T-02 | S | A forged JWT: other algorithm, `none`, another application's audience, another team, a service token, or an org-wide token. | M | H | M-01 | V-01 | L |
| T-03 | S | **Stolen Access session**, or the user's mailbox or identity provider is taken over. | M | H | M-05, M-06, M-08, M-32 | V-04, V-05 | L: a passkey and the shell box password are still needed |
| T-04 | S, E | **Stolen ShellHatch session** on its own. | L | H | M-01, M-05, M-07 | V-01, V-06, V-07 | L: useless without an Access token for the same person |
| T-05 | S, E | **Both cookies stolen**, for example by an infostealer. The thief tries to attach to a running shell. | M | H | M-05, M-07, M-18, M-19, M-34 | V-06, V-07, V-08, V-09, V-24 | L: R-03 |
| T-06 | S | Session fixation: the attacker plants a session ID before login. | L | H | M-05 | V-06 | L |
| T-07 | E | A session outlives the Access token, a timeout, or a revocation in Cloudflare. | M | H | M-07 | V-07 | L: R-09 |

### Passkey, registration and recovery

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-08 | S, E | **Abuse of registration**: someone with Access registers their own passkey by guessing, replaying or reusing a setup code. | M | H | M-09, M-11, M-12 | V-10, V-11 | L |
| T-09 | T, D | **Abuse of recovery**: the working passkey is replaced or lost by a failed or interrupted recovery. | M | H | M-10 | V-12 | L |
| T-10 | S | Replay of a passkey response, or one obtained on a phishing site or a sibling subdomain. | M | H | M-08 | V-05 | L |
| T-11 | S, E | **Unattended client PC**: someone uses an open terminal, or signs in with an unlocked vault. | M | H | M-05, M-08, M-19, M-20, M-32 | V-05, V-06, V-09 | M: R-07 |
| T-12 | S, I | **Compromised client PC**: malware reads the screen, keys and passwords, or drives the browser. | M | H | M-05, M-19 | V-06, V-09 | H: R-02 |

### Network

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-13 | S, E | **LAN attacker** reaches the published port in spite of `127.0.0.1` (F-1), or another container does. | M | H | M-01, M-24, M-27 | V-01, V-03, V-14 | L |
| T-14 | S, I | **SSH man-in-the-middle** between ShellHatch and the shell box steals the password. | L | H | M-21, M-28, M-38 | V-13, V-25 | L |
| T-15 | I | Cloudflare, or someone who took over the Cloudflare account, reads traffic or changes the JavaScript. | L | H | M-32 | None possible | M: R-01 |
| T-16 | E | Someone makes ShellHatch itself connect to another host. (Connecting onward from the shell box is its purpose, see T-43.) | L | M | M-28 | V-13 | L |

### Browser

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-17 | S, E | **Cross-site WebSocket hijacking**: another site opens a WebSocket with the user's cookies. | M | H | M-05, M-13 | V-04, V-15 | L |
| T-18 | T | CSRF on login, setup or logout, including logging the user in as someone else. | M | M | M-05, M-13 | V-15 | L |
| T-19 | E, I | **XSS**: script in the page reads the screen and types commands. | L | H | M-14, M-15, M-16 | V-16, V-17 | L |
| T-20 | T | Clickjacking: the login page or terminal is framed. | L | H | M-14 | V-16 | L |
| T-21 | I | Pages, scripts or terminal data stay in a browser or Cloudflare cache. | L | M | M-33 | V-16 | L |

### Terminal

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-22 | T, E | **Malicious terminal output**: escape sequences that type into the shell, change the clipboard, fake a title or exploit the parser. | M | H | M-14, M-16, M-29 | V-16, V-17 | L |
| T-23 | S | Malicious output prints a fake login prompt or a misleading link. | M | M | M-16, M-20 | V-17 | M: R-10 |
| T-24 | T, E | **Poisoned clipboard**: copied text hides an end-of-paste marker, so lines run at once (F-7). | M | H | M-17 | V-18 | L: R-19 |
| T-25 | T, E | Pasted lines run at once because the shell does not support bracketed paste. | M | M | M-17 | V-18 | M: R-06 |
| T-26 | S, E | **Terminal takeover**: attaching to a terminal by guessing its ID, or quietly attaching alongside the user. | L | H | M-06, M-18, M-34 | V-04, V-08, V-24 | L |
| T-27 | I | A detached SSH session, still logged in, waits for whoever comes next. | M | H | M-05, M-18, M-19, M-34 | V-08, V-09, V-24 | L |

### Secrets and logs

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-28 | I | The shell box password leaks through logs, errors, disk, memory dumps or the scrollback buffer. | M | H | M-22, M-23 | V-19, V-20 | L: R-08, R-18 |
| T-29 | I | A password typed at the username prompt ends up in the log. | M | H | M-23 | V-20 | L |
| T-30 | R | Break-in attempts leave no trace, or log lines can be forged with line breaks. | M | M | M-23 | V-20 | L |
| T-31 | T | The stored passkey record is changed or corrupted. | L | H | M-10, M-11, M-26 | V-12, V-14 | L: R-04 |

### Availability

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-32 | D | **Denial of service**: many requests, slow connections, huge messages, endless output, or junk tokens (F-5). | M | M | M-04, M-12, M-24, M-26 | V-02, V-11, V-21 | L |
| T-33 | D | Rate limiting is used to lock the user out for good. | M | M | M-12 | V-11 | L |
| T-34 | D | Failed logins make sshd block ShellHatch itself (F-11). | M | M | M-25 | V-22 | L |

### Shell box

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-39 | T, E | A hostile program in the shell box attacks the login: replaces the passkey, creates a setup code or reads sessions. | M | H | M-01, M-11, M-35 | V-01, V-25 | L |
| T-40 | T, E | A hostile program changes the shell box password or host key, to get back in later. | M | H | M-36 | V-26 | L |
| T-41 | S, I | **SSH man-in-the-middle** between the shell box and another server. | M | H | M-37 | V-27 | M: R-13 |
| T-42 | I, E | A hostile program in the shell box reads passwords as they are typed, or uses open SSH connections. | M | H | M-37, M-39 | V-27 | M: R-14 |
| T-43 | E | The shell box is used to scan or attack the LAN, the host or the internet. | M | H | M-26, M-35, M-39 | V-14, V-25 | M: R-15 |
| T-44 | D | A program in the shell box uses up memory or processes and slows down the host. | M | M | M-26 | V-14 | L |
| T-45 | S, E | Someone reaches the SSH port of the shell box directly and skips Access and the passkey. | L | H | M-38 | V-03, V-25 | L |
| T-46 | E | A program keeps running after logout, for example in tmux, with open SSH connections. | M | M | M-19, M-39 | V-09 | M: R-16 |

### Containers and supply chain

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-35 | E | **Container escape** after ShellHatch is compromised, or by a program in the shell box. | L | H | M-26, M-27 | V-14 | M: R-05 |
| T-36 | I, E | A compromised ShellHatch process steals the next password typed, or attacks the LAN from inside. | L | H | M-26, M-29, M-32, M-35 | V-14, V-23, V-25 | M: R-11 |
| T-37 | T, E | **Supply chain attack**: a malicious Go module, npm package, base image or CI action. | M | H | M-29, M-30 | V-23 | M: R-11 |
| T-38 | T | The host builds something else than the code CI checked. | L | H | M-29, M-31, M-32 | V-23 | L |
| T-47 | T, E | **Hostile build tool**: while building, a dependency runs its code on the host instead of at GitHub. | L | H | M-29, M-31 | V-23 | M: R-17 |

## 8. Mitigations

| ID | Mitigation |
|---|---|
| M-01 | **Access JWT on every request and upgrade.** Verified with go-oidc: RS256 only, exact issuer, our audience, `exp`, `nbf`, `type` is `app`, and `email` equals the configured address. The token is read only from `Cf-Access-Jwt-Assertion`. Zero or several such headers, or a missing email, is a refusal. This check wraps the whole router, so a new route cannot forget it. |
| M-02 | **Fail closed.** ShellHatch does not start when a required setting is missing or invalid. If signing keys cannot be fetched, every request gets a 503. There is no "development mode" or switch that turns verification off. Tests use their own signing key and issuer instead. |
| M-03 | **Second check in cloudflared** (*Protect with Access*, or `access: required: true`, with team name and audience tag). Configured by the operator, documented in the README. |
| M-04 | **Key fetching is limited** to one request per 30 seconds. Known keys stay usable meanwhile. |
| M-05 | **ShellHatch sessions.** 256-bit random ID in a `__Host-` cookie with `Secure`, `HttpOnly`, `SameSite=Strict`. The server keeps only a SHA-256 hash, only in memory. A new ID is issued at login. Tied to the Access user (`sub`). Ends after 30 minutes idle or 12 hours in total, both configurable. Only keys, clicks and pastes count as activity. The page reports them with its heartbeat. Terminal output never counts, nor does WebSocket traffic, because xterm.js answers questions of programs by itself. |
| M-06 | **Private by default.** A short explicit list names the public routes. Everything else needs a session, including the terminal's own JavaScript. |
| M-07 | **WebSocket lifetime.** Closed at the earliest of Access token expiry, session idle timeout and session absolute timeout. The page also sends a small HTTP heartbeat every 60 seconds. That passes through Cloudflare, so it stops when access is revoked there. After 3 minutes without one, the server closes the WebSocket. |
| M-08 | **Passkey login** with go-webauthn. User verification required, RP ID and origin checked, single-use challenge valid for 5 minutes, bound to the browser, the Access user and the purpose it was asked for. Signature counters are not used: synced passkeys do not have them. The RP ID should be the full hostname, not the parent domain, so sibling subdomains cannot use the passkey. |
| M-09 | **Setup code.** 128 random bits, valid for 15 minutes, usable once, only one active at a time. Only its hash is kept, only in memory. Using it yields a ticket cookie bound to that browser, which expires at the same moment as the code. The setup page does nothing when no code is active. |
| M-10 | **Two-step replacement.** The new passkey is held aside until it has completed a real sign-in. Only then is the record replaced, in one atomic file rename, and all sessions and terminals ended. Every registration uses a new random WebAuthn user ID, because password managers may overwrite a passkey that has the same user ID, which would destroy the old one too early. |
| M-11 | **Setup codes only from the server.** The command talks to a Unix socket on an in-memory filesystem, readable by the container user only. No HTTP route can create a code. |
| M-12 | **Rate limits that recover.** Token buckets per Access user and client address refill steadily. No counter ever disables the account or the passkey. A setup code allows 10 wrong attempts per minute, which is harmless against 128 bits. |
| M-13 | **Origin check.** Every state-changing request and every WebSocket upgrade must carry exactly the configured `Origin`. A missing `Origin` is a refusal. Reads never change state. |
| M-14 | **Strict CSP and headers.** `default-src 'none'`, scripts only from our own origin, no inline script, no `unsafe-inline`, no `unsafe-eval`, no external hosts, no framing. Only the terminal page allows styles with a per-response nonce (F-6). Also `nosniff`, `no-referrer`, COOP, CORP and a restrictive Permissions-Policy. |
| M-15 | **No HTML from strings.** Only `textContent` and DOM calls. ESLint forbids `innerHTML` and similar. |
| M-16 | **Contained terminal output.** No clipboard, image or web-link add-ons; window reports off. Titles are shortened, stripped of control and direction characters, and shown as text. Links show their real address and open only after confirmation, `http(s)` only. Replies are discarded while old output is replayed (F-8). |
| M-17 | **Safe paste.** Escape and other control characters, except tab and line breaks, are removed before the text is bracketed. Line breaks stay intact. Clipboard text that a phone keyboard inserts as if it was typed gets the same treatment, and so does a right-click. The page reads the clipboard only after a right-click or the Paste key, and writes to it only after the user selects text or presses Ctrl+C. |
| M-18 | **Terminal ownership.** 128-bit random terminal IDs, checked against the authenticated user on every attach. One browser at a time: a new attach disconnects the old one, which shows a clear message. |
| M-19 | **Logout ends everything ShellHatch opened**: all sessions, WebSockets, and terminals in the shell box. Detached terminals close after 15 minutes (configurable). |
| M-20 | **Lock on expiry.** When a session ends, the page removes the terminal content and shows the sign-in page. When only the Cloudflare sign-in ended, it also removes the content, and asks to sign in there again. Without a connection, the page watches the clock itself. The shell box login is visibly labelled as coming from ShellHatch, outside the terminal text area. |
| M-21 | **Pinned host key of the shell box.** The full public key is in the configuration. No trust on first use, no way to skip it. A mismatch stops the login **before** the password is asked. |
| M-22 | **Password only while logging in.** Read without echo, kept out of the scrollback, handed to the SSH library, then the buffer is wiped and all references dropped. Input typed ahead during login is discarded, not sent to the shell. Core dumps are off. |
| M-23 | **Structured logs with fixed fields.** Login results, reason codes, time, client address. No request bodies, headers, cookies or terminal data. The shell box username is logged only after a **successful** login, because people type passwords into the wrong field. |
| M-24 | **Limits.** Request and message sizes, header size, read and write timeouts, 8 terminals, 256 KiB scrollback per terminal, 2 minutes for each try to log in to the shell box, and back-pressure so that output cannot fill memory. |
| M-25 | **Login attempt budget.** 3 tries per terminal and 5 failures per 10 minutes overall, then a wait with a visible countdown. sshd's own address blocking is off, because it would block ShellHatch as a whole (F-11). |
| M-26 | **Container hardening, for both containers.** Non-root, read-only filesystem, all capabilities dropped, `no-new-privileges`, no `docker.sock`, no host folders, memory and process limits. The process limit of the shell box is set twice, because DSM kernels can ignore the first (F-10). The ShellHatch image has no shell. The shell box has no `sudo` and cannot install system packages while running; tools are part of its image. |
| M-27 | **Network.** ShellHatch's port is published on `127.0.0.1` only. ShellHatch has one network for incoming and key requests, and one internal network with the shell box. Because of F-1, it still treats every connection as hostile. |
| M-28 | **Fixed SSH target**: the shell box, from the configuration. The browser cannot influence it. |
| M-29 | **Few, pinned dependencies.** Lock files with hashes, base images by digest, no npm install scripts, weekly update proposals that a person reviews. |
| M-30 | **CI.** Tests, linters, govulncheck and npm audit must pass. Actions are pinned by commit, with read-only permissions by default. |
| M-31 | **Built from checked source.** The host builds both images from a commit that passed CI. The base images, npm packages, Go modules and Debian snapshot are fixed, so the host uses what CI tested. No ready-made image is ever fetched in their place. `.env` stays out of the build. A private copy of the repository is fetched with a deploy key that can only read this repository, and that only root on the host can use. |
| M-32 | **Operator checklist** in the README: hardware-key or passkey MFA on the Cloudflare account and identity provider; Access cookie set to HttpOnly; Cloudflare features that inject scripts turned off for this hostname; short Bitwarden vault timeout and *master password re-prompt* on the ShellHatch item; firewall rule on the host that limits the ShellHatch container to HTTPS and DNS; a shell box password used nowhere else and kept outside the Bitwarden vault that holds the passkey; two-factor login on the host, because Cloudflare could see a NAS password typed in the terminal; no write access for others to the shared folder with the source. |
| M-33 | **`Cache-Control: no-store`** on every page and API response. |
| M-34 | **Cookies alone never open a running terminal.** Attaching also needs one of two secrets that are not cookies. (1) A *reconnect key*: 256 random bits, given to the tab over the WebSocket, replaced at every attach, and kept in that tab's `sessionStorage`. The old key works until the page confirms that it stored the new one. It makes refresh and reconnect work without a prompt. (2) A *passkey ticket*: returned in the response body of a successful passkey check, valid for 2 minutes in that session only, and usable once per terminal. Signing in yields one too, so there is no second prompt right after login; the login page hands it over through `sessionStorage`, and the terminal page removes it at once. The server keeps only hashes. Secrets travel in the first WebSocket message, never in a URL. The terminal list shows only ID and start time, no titles. |
| M-35 | **Two separate containers.** The shell box has no volume, socket or process in common with ShellHatch. It cannot connect to ShellHatch at all: the HTTP port listens only on the network for cloudflared, and only ShellHatch opens the SSH connection. Without that, the Access JWT check (M-01) would still refuse it. |
| M-36 | **Login data out of reach.** Password hash and host key live on their own volume, owned by root and not writable from the shell. The shell **can read** both, because sshd runs as the same user (R-18). They change only through `setup-login`, run by root on the host. There is no default password: without a login, the shell box does not start. |
| M-37 | **Host keys of other servers.** `ssh` asks before trusting a new server, and refuses when a known server's key has changed. The list of known servers survives restarts. |
| M-38 | **Shell box not reachable from outside.** No published port. sshd listens only on the internal network with ShellHatch. Port, agent and X11 forwarding into the shell box are off, and so is login with keys. |
| M-39 | **Nothing valuable by default.** No SSH keys, no passwords and no rights on other servers are stored in the shell box. The README explains the risk of adding keys, and recommends keys with a passphrase if they are needed. |

## 9. Tests

Each ID will appear in the name or comment of the tests that implement it, so
that CI can check that none is missing.

| ID | Test | Level |
|---|---|---|
| V-01 | JWT refused: missing, duplicated, wrong signature, `none`, HS256, wrong issuer, wrong audience, expired, not yet valid, `org` type, no email, other email. Accepted: valid one. Applied to **every** registered route and the upgrade. | Unit, integration |
| V-02 | Start-up fails for each missing or invalid setting. 503 when keys cannot be fetched. Key rotation works. Junk tokens cause at most one key fetch per 30 seconds. | Unit, integration |
| V-03 | From another device on the LAN: the port is closed, or answers only with a refusal. | Manual, on the host |
| V-04 | Each private route and asset refuses a request that has Access but no session. | Integration |
| V-05 | Passkey login refused: no user verification, wrong origin, wrong RP ID, reused or expired challenge, unknown credential, revoked credential. Synced passkey accepted. | Unit, browser |
| V-06 | Cookie flags, new ID at login, idle and absolute timeout, output and heartbeats without activity do not extend a session, a session from another Access user is refused. | Unit, integration |
| V-07 | WebSocket closes on Access expiry, idle timeout, absolute timeout and missing heartbeats. | Integration |
| V-08 | Unknown or foreign terminal ID refused with the same answer. A second attach disconnects the first. | Integration |
| V-09 | Logout ends all sessions, WebSockets and terminals in the shell box. A detached terminal closes on time. Terminal text is gone from the page. | Integration, browser |
| V-10 | Setup code: valid once, refused when reused, expired (15 minutes), replaced by a newer code, or absent. Ticket bound to one browser. Admin socket permissions. | Unit, integration |
| V-11 | Limits trigger, then recover without help. One client address cannot block another. | Unit |
| V-12 | Recovery: old passkey works until the new one has signed in, then is refused. All sessions end. An interruption at each step leaves exactly one working passkey. | Unit, integration, browser |
| V-13 | Wrong shell box host key refused, and the password prompt never appears. Target cannot be set by a request. | Integration |
| V-14 | Both running containers are non-root, read-only, without capabilities or extra mounts, with memory and process limits. Only ShellHatch has a port, bound to loopback. | CI on the built images and compose file |
| V-15 | State-changing requests and upgrades refused with a foreign, `null` or missing `Origin`. | Integration |
| V-16 | Exact headers on every response. Full use of the app causes no CSP violation in Chromium, Firefox and WebKit. | Integration, browser |
| V-17 | Hostile output: queries during replay, clipboard sequence, long title, title with HTML and direction characters, `javascript:` link. | Unit, browser |
| V-18 | Ctrl+C with and without a selection. Multi-line Ctrl+V keeps its line breaks, is bracketed when supported, and runs nothing before Enter. Hidden end-of-paste marker removed. The same for a right-click. Selecting copies the text that is selected now, never an older selection. | Unit, browser |
| V-19 | Password is not echoed, not in scrollback, not on disk. Typed-ahead input does not reach the shell. | Integration |
| V-20 | A full login with marker values for every secret. None appears in the logs. Login success and failure do appear. Line breaks are escaped. | Integration |
| V-21 | Oversized messages, slow requests, too many terminals and endless output stay within limits. | Integration |
| V-22 | The attempt budget stops further tries, then recovers. After many failures the right password still works. | Unit, integration |
| V-23 | CI fails on known vulnerabilities, lock file changes that do not match, unpinned images or actions, and a compose file that names an image we do not build. CI builds with the same command as the host. | CI |
| V-24 | Attaching to a running terminal with valid cookies only is refused. A wrong, replaced or other terminal's reconnect key is refused, and so is an expired or reused passkey ticket. Refresh and reconnect in the same tab need no prompt. | Integration, browser |
| V-25 | From inside the shell box: no connection to ShellHatch is possible, and its passkey volume and admin socket are not there. From another container or the host network, the SSH port is closed. Forwarding is refused. | Integration, on the compose file |
| V-26 | From the shell, changing the password hash, host key or sshd settings fails. Without a login, the shell box does not start. | Integration |
| V-27 | `ssh` asks about an unknown server, refuses a changed key, does not echo the password, and remembers known servers after a restart. A fresh shell box contains no keys. | Integration |
| V-28 | The shell is complete: Ctrl+C, job control, resizing, tab completion, multi-line paste that waits for Enter, tmux, and the promised tools. | Integration |

## 10. Accepted risks

**All accepted by the user on 2026-12-28.** R-03 was first reduced with M-34. R-13 to
R-16 came with the shell box. R-19 follows from what the user asked for on 2026-12-29. R-01, R-02, R-07 and R-14 matter most.

| ID | Risk | Why it is accepted | What limits it |
|---|---|---|---|
| R-01 | **Cloudflare can read everything, including every password typed in the terminal**, and could change the page. | It follows from the chosen route. Encrypting in the browser would not help, because Cloudflare also delivers the JavaScript that would do it. | M-32. Alternative: SSH over a VPN. |
| R-02 | Malware on the client PC controls whatever the user can do while signed in. | No web application can prevent this. | Short timeouts, logout. |
| R-03 | A thief with both cookies can see that terminals exist, end them, and try shell box passwords within the budget of M-25. A thief who **also** copies the tab's `sessionStorage` can use a running shell until a timeout. | Reconnecting without a prompt needs some secret in the browser. | M-34, 30 minutes idle, HttpOnly, visible takeover, logout. |
| R-04 | Root on the host can do anything, including issue a setup code. | Root already owns everything ShellHatch protects. | – |
| R-05 | A kernel flaw allows escape. A NAS often has an old kernel and an old Docker version. The shell box makes this more relevant, because it runs arbitrary programs. | Only the supplier of the host system can update these. | M-26. Keep the host updated. |
| R-06 | Pasted lines run at once in a program or on a server without bracketed paste. | Required: no confirmation dialog. | On by default in the shell box (F-14). The README explains how to turn it on elsewhere. |
| R-07 | The passkey is as safe as the Bitwarden vault. An unlocked vault may be enough to sign in (F-9). ShellHatch only sees the claim "user verified". | One synced passkey without attestation is a requirement. | The shell box password is still needed for a new shell, provided it is not in the same vault. M-32. |
| R-08 | Copies of the password may stay in process memory for a while. The Go SSH library takes it as a string, which cannot be wiped. | Unavoidable without writing our own SSH code. | No core dumps, non-root, no shell in the image. |
| R-09 | After a revocation in Cloudflare, an open WebSocket can live up to 3 more minutes. | Closing sooner needs more frequent heartbeats. | M-07. |
| R-10 | A program in the terminal can print a convincing fake prompt. | Every terminal has this. | M-20. |
| R-11 | A new flaw or hidden backdoor in a dependency. | Cannot be excluded. | M-26, M-29, M-30. |
| R-12 | No access when Cloudflare or the internet connection is down, or when ShellHatch restarts (sessions live in memory). | Simplicity, and nothing secret on disk. | Direct SSH on the LAN stays available. |
| R-13 | The first connection to a new server relies on the user checking its key. | Normal for SSH, and any server must be reachable. | M-37. |
| R-14 | A hostile program that the user runs in the shell box can read what is typed there and use open connections. | A full shell can run anything. | M-39, M-35: it cannot reach the login. |
| R-15 | The shell box can reach any server on the LAN and the internet. | Required for free use of `ssh`. | It has no rights there without a password. A firewall rule can limit it. |
| R-16 | Programs in tmux or started with `nohup` survive logout, until the shell box restarts. | Part of a complete shell. Getting back to them needs the full login. | M-39. |
| R-17 | Build tools run on the host as root in a temporary container, with network access and without the limits of M-26. | Follows from building on the host. Before that, they ran at GitHub. | M-29: everything is pinned and runs in CI first. Building happens only when updating, and no secret is part of it. |
| R-18 | A hostile program in the shell box can copy the password hash and the host key of the shell box. It can then try to crack the password, or pretend to be the shell box to someone on the internal network, where only the two containers are. | An SSH server without root has to be able to read both. | yescrypt makes guessing slow. The README asks for a long password that is used nowhere else. A password alone gives no access: Cloudflare Access and the passkey come first. |
| R-19 | Text goes to the clipboard as soon as it is selected, so other programs on the PC, and a clipboard that syncs, can read it. A right-click by accident pastes without a question. | Asked for: copy and paste like in PuTTY. | M-17: several lines still wait for Enter where bracketed paste works (R-06). Do not select passwords on the screen. |

## 11. Change log

| Date | Change |
|---|---|
| 2026-12-28 | First version, before any code. |
| 2026-12-28 | Added M-34, V-24 and E10: a running terminal cannot be opened with cookies alone. Reduced T-05 and R-03. Extended M-32. Approved. |
| 2026-12-28 | **Shell box.** The login leads to a separate container with a complete shell instead of the NAS. Added T-39 to T-46, M-35 to M-39, V-25 to V-28, R-13 to R-16, F-13 to F-15. Changed R-01, R-05, R-06, M-25 to M-28, M-31. Approved. |
| 2026-12-28 | Built the terminals and the interface. Made M-05, M-20, M-24, M-31 and M-34 more precise. Settled F-6. Final review: the page now also locks without a connection (M-20), and catches clipboard text from phone keyboards (M-17). No new routes, stored values on the server, or risks. |
| 2026-12-28 | **The NAS builds the images itself**, instead of downloading published ones. Changed TB6, E8, T-38, M-31, M-32 and V-23. Added T-47, F-16 and R-17. The NAS stores a read-only deploy key for the source. Moved the internal network out of the ranges that Docker hands out itself; M-27 and M-38 stay the same. Added a second process limit and an own user ID for the shell box (F-10, M-26). All container addresses are fixed, so that ShellHatch cannot take the address of the shell box, and firewall rules (M-32) keep matching. |
| 2026-12-28 | After an external review: the shell box can no longer connect to the HTTP port of ShellHatch (M-35, V-25), the readable password hash and host key are named as R-18, and the README explains M-03. |
| 2026-12-28 | Made the texts fit any Linux host instead of only a Synology NAS. "The NAS" is now "the host". What was measured on a Synology NAS still says so. No threat, mitigation, route or stored value changed. |
| 2026-12-29 | Selecting text copies it, and a right-click pastes. Extended M-17 and V-18, added R-19. No new routes, permissions in the headers or stored values. |
| 2027-01-01 | The installation makes `.env` readable by root only (E8). It holds no secrets, but does hold the email address and the Cloudflare settings. |
