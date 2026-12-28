# ShellHatch threat model

| | |
|---|---|
| Status | **Approved on 2026-12-28**, including the accepted risks in section 10. Mitigations and tests are built step by step; see the [implementation plan](IMPLEMENTATION_PLAN.md) for progress. |
| **Design change pending** | The user wants to log in to a *shell box* and use SSH from there to several servers, not a direct shell on the NAS. Everything below about sshd on the NAS will be revised first. See section 0 of the implementation plan. |
| Last changed | 2026-12-28 |
| Update when | A route, dependency, trust boundary, timeout, stored value or login step changes. The same commit must update this file. |

ShellHatch puts a shell on a NAS behind a web page. DSM allows SSH only for
accounts in the `administrators` group, and those accounts can use `sudo`. So
**one hijacked terminal means full control of the NAS**. That drives every
"High" impact rating below.

## 1. Scope

**In scope:** the ShellHatch server, its web frontend, its container and compose
file, its build pipeline, and how it uses Cloudflare Access, cloudflared,
WebAuthn and the SSH server on the NAS.

**Out of scope:** security of DSM itself, of Cloudflare's own systems, and of
Bitwarden. We rely on them. What happens when one of them fails is covered as a
threat or accepted risk.

There is exactly one user. "The user" and "the operator" are the same person.

## 2. Assets

| ID | Asset | Needs |
|---|---|---|
| A1 | Shell access to the NAS (in practice: root, through `sudo`) | Confidentiality, integrity |
| A2 | SSH password | Confidentiality |
| A3 | Keystrokes and terminal output | Confidentiality, integrity |
| A4 | ShellHatch session cookie | Confidentiality |
| A5 | Cloudflare Access token | Confidentiality |
| A6 | Passkey private key (held by Bitwarden, never by ShellHatch) | Confidentiality |
| A7 | Stored passkey record (a public key, not a secret) | **Integrity**: replacing it is a takeover |
| A8 | Setup code | Confidentiality, for 15 minutes |
| A9 | Configuration, including the pinned SSH host key | Integrity |
| A10 | Source code, dependencies and container image | Integrity |
| A11 | Login log | Integrity, no secrets inside |
| A12 | Availability of ShellHatch and of the NAS | Availability |

## 3. Attackers

| Attacker | Starts with |
|---|---|
| Internet stranger | The public hostname |
| Access thief | A stolen Access token, or control of the user's mailbox or identity provider |
| Cookie thief | Access token **and** ShellHatch cookie, for example from an infostealer |
| Malicious website | A tab in the user's browser |
| Person at the desk | An unlocked, unattended client PC |
| LAN attacker | A device on the same network as the NAS |
| Hostile content | Control over bytes the terminal prints, or over text the user copies |
| Supply chain attacker | A dependency, base image, CI action or registry account |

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
  subgraph NAS["Synology NAS"]
    Tunnel["cloudflared<br/>native process"]
    Sshd["DSM sshd"]
    Operator["Operator<br/>docker exec as root"]
    subgraph TB4["TB4: ShellHatch container"]
      Http["HTTP and WebSocket"]
      Sessions["Sessions, setup code hash, scrollback<br/>memory only"]
      Terminals["Terminal manager and SSH client"]
      Admin["Admin socket<br/>tmpfs, mode 0600"]
    end
    Volume[("Named volume<br/>passkey record")]
  end
  Keys["Access signing keys"]

  Vault -- "F1 WebAuthn" --> Browser
  Browser -- "F2 HTTPS, WSS" --> Access
  Access -- "F3 tunnel + signed JWT" --> Tunnel
  Tunnel -- "F4 HTTP to 127.0.0.1" --> Http
  Http --> Sessions
  Http -- "F5 keystrokes, output" --> Terminals
  Terminals -- "F6 SSH, pinned host key" --> Sshd
  Http -- "F7 read, replace" --> Volume
  Operator -- "F8 setup-code command" --> Admin
  Admin --> Sessions
  Http -- "F9 HTTPS" --> Keys
```

| Boundary | What crosses it | Why it matters |
|---|---|---|
| TB1 client device to internet | F2 | Everything the browser sends is attacker-controlled until verified. |
| TB2 Cloudflare | F2, F3 | Cloudflare ends TLS. It can read and change all traffic, **including the SSH password** (R-01). |
| TB3 loopback to container | F4 | Plain HTTP. Any local process can connect, and on Synology's Docker possibly the LAN too (T-13). |
| TB4 container to NAS | F6, F7, F8 | Leaves the sandbox. sshd is identified only by its pinned key. |
| TB5 terminal output to browser | F5 | Output is untrusted data that a complex parser interprets. |
| TB6 build pipeline to image | – | Whatever is built is what gets full trust. |

The SSH login (username and password) travels F2 → F3 → F4 → F5 → F6. It is never
written anywhere on that path.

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
| E7 | Admin socket: `shellhatch setup-code`, `shellhatch healthcheck` | Root on the NAS, through `docker exec` |
| E8 | Environment variables and compose file | Root on the NAS |
| E9 | Bytes received from sshd | Pinned host key |
| E10 | `POST /api/confirm/*` (passkey check before opening a running terminal) | Access, session, Origin |

There is no HTTP health endpoint, because it would need an exception to the
"Access on every request" rule. The container health check uses E7.

## 6. Facts the design depends on

Checked on 2026-12-28. "Unconfirmed" items must be settled at the step named in
the [implementation plan](IMPLEMENTATION_PLAN.md).

| ID | Fact | Status | Consequence |
|---|---|---|---|
| F-1 | Docker older than 28.0.0 lets hosts on the same network segment reach ports published on `127.0.0.1` ([Docker docs](https://docs.docker.com/engine/network/port-publishing/)). The newest Container Manager version found is 24.0.2 ([release notes](https://www.synology.com/en-us/releaseNote/ContainerManager)). | Documented; check your version with `docker version` | Loopback publishing is a layer, not a wall. The JWT check must hold on its own. |
| F-2 | Service tokens produce valid Access JWTs with no `email` and an empty `sub` ([Cloudflare docs](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/authorization-cookie/application-token/)). | Documented | A missing email is a refusal, never a pass. |
| F-3 | Access rotates signing keys every 6 weeks by default and keeps the old one valid for 7 days. | Documented | Keys are fetched and refreshed, never hard-coded. |
| F-4 | Cloudflare documents no way for an origin to learn that an unexpired JWT was revoked. | Inferred from the docs | Needs the heartbeat lease (M-07). |
| F-5 | go-oidc fetches the signing keys again for every token it cannot verify, with no rate limit. | Read in source, v3.22.0 | Junk tokens could trigger endless outbound requests. M-04 limits them. |
| F-6 | xterm.js 6.0.0 needs inline styles. Under a strict CSP it loses its colours and layout. Setting a nonce on its `<style>` elements and routing its `style` attributes through the CSSOM fixes this with **zero** CSP violations. | Tested in Chromium | No `unsafe-inline` needed. Firefox and Safari still to be tested. |
| F-7 | xterm.js does **not** remove an end-of-paste marker (`ESC[201~`) from pasted text. | Tested | A poisoned clipboard could run commands. M-17 prevents it. |
| F-8 | xterm.js answers terminal queries found in its input, so replaying old output makes it "type" into the shell. | Tested | Replies are discarded during replay (M-16). |
| F-9 | Whether the Bitwarden extension really asks for a PIN, biometric or master password when a site requires user verification and the vault is already unlocked. Its [developer docs](https://contributing.bitwarden.com/architecture/deep-dives/passkeys/implementations/provider/browser-extension) say user verification is "not yet fully" supported; forum reports conflict. | **Unconfirmed** | Assume an unlocked vault may be enough to sign in (T-11, R-07). |
| F-10 | A CPU limit in compose can fail on DSM kernels ("NanoCPUs can not be set"), while a memory limit works. Reported by users. | **Unconfirmed** for your model, as is `pids_limit` | No CPU limit by default. Test both on the NAS. |
| F-11 | DSM Auto Block counts failed SSH logins per source address. All ShellHatch logins share one address. | Documented, shared address inferred | M-25 stays below the DSM threshold. |
| F-12 | Signing in on a PC by scanning a QR code with a phone that uses Bitwarden works on Android 14+, by user reports. No confirmation found for iPhone. | **Unconfirmed** | Test with your phone. Needs Bluetooth on both devices. |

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
| T-03 | S | **Stolen Access session**, or the user's mailbox or identity provider is taken over. | M | H | M-05, M-06, M-08, M-32 | V-04, V-05 | L: a passkey and the SSH password are still needed |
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
| T-12 | S, I | **Compromised client PC**: malware reads the screen, keys and SSH password, or drives the browser. | M | H | M-05, M-19 | V-06, V-09 | H: R-02 |

### Network

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-13 | S, E | **LAN attacker** reaches the published port in spite of `127.0.0.1` (F-1), or another container does. | M | H | M-01, M-24, M-27 | V-01, V-03, V-14 | L |
| T-14 | S, I | **SSH man-in-the-middle** between the container and sshd steals the SSH password. | L | H | M-21, M-28 | V-13 | L |
| T-15 | I | Cloudflare, or someone who took over the Cloudflare account, reads traffic or changes the JavaScript. | L | H | M-32 | None possible | M: R-01 |
| T-16 | E | A user of ShellHatch makes it connect to another host (SSRF through SSH). | L | M | M-28 | V-13 | L |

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
| T-24 | T, E | **Poisoned clipboard**: copied text hides an end-of-paste marker, so lines run at once (F-7). | M | H | M-17 | V-18 | L |
| T-25 | T, E | Pasted lines run at once because the shell does not support bracketed paste. | M | M | M-17 | V-18 | M: R-06 |
| T-26 | S, E | **Terminal takeover**: attaching to a terminal by guessing its ID, or quietly attaching alongside the user. | L | H | M-06, M-18, M-34 | V-04, V-08, V-24 | L |
| T-27 | I | A detached SSH session, still logged in, waits for whoever comes next. | M | H | M-05, M-18, M-19, M-34 | V-08, V-09, V-24 | L |

### Secrets and logs

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-28 | I | The SSH password leaks through logs, errors, disk, memory dumps or the scrollback buffer. | M | H | M-22, M-23 | V-19, V-20 | L: R-08 |
| T-29 | I | A password typed at the username prompt ends up in the log. | M | H | M-23 | V-20 | L |
| T-30 | R | Break-in attempts leave no trace, or log lines can be forged with line breaks. | M | M | M-23 | V-20 | L |
| T-31 | T | The stored passkey record is changed or corrupted. | L | H | M-10, M-11, M-26 | V-12, V-14 | L: R-04 |

### Availability

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-32 | D | **Denial of service**: many requests, slow connections, huge messages, endless output, or junk tokens (F-5). | M | M | M-04, M-12, M-24, M-26 | V-02, V-11, V-21 | L |
| T-33 | D | Rate limiting is used to lock the user out for good. | M | M | M-12 | V-11 | L |
| T-34 | D | Failed SSH logins make DSM Auto Block ban ShellHatch itself (F-11). | M | M | M-25 | V-22 | L |

### Container and supply chain

| ID | STRIDE | Threat | L | I | Mitigations | Tests | Left |
|---|---|---|---|---|---|---|---|
| T-35 | E | **Container escape** after ShellHatch itself is compromised. | L | H | M-26, M-27 | V-14 | M: R-05 |
| T-36 | I, E | A compromised ShellHatch process steals the next SSH password, or attacks the LAN from inside. | L | H | M-26, M-29, M-32 | V-14, V-23 | M: R-11 |
| T-37 | T, E | **Supply chain attack**: a malicious Go module, npm package, base image or CI action. | M | H | M-29, M-30 | V-23 | M: R-11 |
| T-38 | T | The image on the NAS is not the image CI built. | L | H | M-31 | V-23 | L |

## 8. Mitigations

| ID | Mitigation |
|---|---|
| M-01 | **Access JWT on every request and upgrade.** Verified with go-oidc: RS256 only, exact issuer, our audience, `exp`, `nbf`, `type` is `app`, and `email` equals the configured address. The token is read only from `Cf-Access-Jwt-Assertion`. Zero or several such headers, or a missing email, is a refusal. This check wraps the whole router, so a new route cannot forget it. |
| M-02 | **Fail closed.** ShellHatch does not start when a required setting is missing or invalid. If signing keys cannot be fetched, every request gets a 503. There is no "development mode" or switch that turns verification off. Tests use their own signing key and issuer instead. |
| M-03 | **Second check in cloudflared** (`access: required: true`, with team name and audience tag). Configured by the operator, documented in the README. |
| M-04 | **Key fetching is limited** to one request per 30 seconds. Known keys stay usable meanwhile. |
| M-05 | **ShellHatch sessions.** 256-bit random ID in a `__Host-` cookie with `Secure`, `HttpOnly`, `SameSite=Strict`. The server keeps only a SHA-256 hash, only in memory. A new ID is issued at login. Tied to the Access user (`sub`). Ends after 30 minutes idle or 12 hours in total, both configurable. Only real user input counts as activity, not terminal output or heartbeats. |
| M-06 | **Private by default.** A short explicit list names the public routes. Everything else needs a session, including the terminal's own JavaScript. |
| M-07 | **WebSocket lifetime.** Closed at the earliest of Access token expiry, session idle timeout and session absolute timeout. The page also sends a small HTTP heartbeat every 60 seconds. That passes through Cloudflare, so it stops when access is revoked there. After 3 minutes without one, the server closes the WebSocket. |
| M-08 | **Passkey login** with go-webauthn. User verification required, RP ID and origin checked, single-use challenge valid for 5 minutes. The RP ID should be the full hostname, not the parent domain, so sibling subdomains cannot use the passkey. |
| M-09 | **Setup code.** 128 random bits, valid for 15 minutes, usable once, only one active at a time. Only its hash is kept, only in memory. Using it yields a ticket cookie bound to that browser, which expires at the same moment as the code. The setup page does nothing when no code is active. |
| M-10 | **Two-step replacement.** The new passkey is held aside until it has completed a real sign-in. Only then is the record replaced, in one atomic file rename, and all sessions and terminals ended. Every registration uses a new random WebAuthn user ID, because password managers may overwrite a passkey that has the same user ID, which would destroy the old one too early. |
| M-11 | **Setup codes only from the server.** The command talks to a Unix socket on an in-memory filesystem, readable by the container user only. No HTTP route can create a code. |
| M-12 | **Rate limits that recover.** Token buckets per Access user and client address refill steadily. No counter ever disables the account or the passkey. A setup code allows 10 wrong attempts per minute, which is harmless against 128 bits. |
| M-13 | **Origin check.** Every state-changing request and every WebSocket upgrade must carry exactly the configured `Origin`. A missing `Origin` is a refusal. Reads never change state. |
| M-14 | **Strict CSP and headers.** `default-src 'none'`, scripts only from our own origin, no inline script, no `unsafe-inline`, no `unsafe-eval`, no external hosts, no framing. Only the terminal page allows styles with a per-response nonce (F-6). Also `nosniff`, `no-referrer`, COOP, CORP and a restrictive Permissions-Policy. |
| M-15 | **No HTML from strings.** Only `textContent` and DOM calls. ESLint forbids `innerHTML` and similar. |
| M-16 | **Contained terminal output.** No clipboard, image or web-link add-ons; window reports off. Titles are shortened, stripped of control and direction characters, and shown as text. Links show their real address and open only after confirmation, `http(s)` only. Replies are discarded while old output is replayed (F-8). |
| M-17 | **Safe paste.** Escape and other control characters, except tab and line breaks, are removed before the text is bracketed. Line breaks stay intact. |
| M-18 | **Terminal ownership.** 128-bit random terminal IDs, checked against the authenticated user on every attach. One browser at a time: a new attach disconnects the old one, which shows a clear message. |
| M-19 | **Logout ends everything**: all sessions, WebSockets and SSH connections of the user. Detached terminals close after 15 minutes (configurable). |
| M-20 | **Lock on expiry.** When a session ends, the page removes the terminal content and shows the sign-in page. SSH prompts are visibly labelled as coming from ShellHatch, outside the terminal text area. |
| M-21 | **Pinned host key.** The full public key is in the configuration. No trust on first use, no way to skip it. A mismatch stops the login **before** the password is asked. |
| M-22 | **Password only while logging in.** Read without echo, kept out of the scrollback, handed to the SSH library, then the buffer is wiped and all references dropped. Input typed ahead during login is discarded, not sent to the shell. Core dumps are off. |
| M-23 | **Structured logs with fixed fields.** Login results, reason codes, time, client address. No request bodies, headers, cookies or terminal data. The SSH username is logged only after a **successful** login, because people type passwords into the wrong field. |
| M-24 | **Limits.** Request and message sizes, header size, read and write timeouts, 8 terminals, 256 KiB scrollback per terminal, 2 minutes to finish an SSH login, and back-pressure so that output cannot fill memory. |
| M-25 | **SSH attempt budget.** 3 tries per terminal and 5 failures per 10 minutes overall, then a wait with a visible countdown. Kept below the DSM Auto Block threshold, so no Auto Block exception is needed. |
| M-26 | **Container hardening.** Non-root, read-only filesystem, all capabilities dropped, `no-new-privileges`, no `docker.sock`, no NAS folders, one named volume, memory limit, no shell in the image. |
| M-27 | **Network.** Port published on `127.0.0.1` only, own Docker network with no other containers. Because of F-1, ShellHatch still treats every connection as hostile. |
| M-28 | **Fixed SSH target** from the configuration. The browser cannot influence it. |
| M-29 | **Few, pinned dependencies.** Lock files with hashes, base images by digest, no npm install scripts, weekly update proposals that a person reviews. |
| M-30 | **CI.** Tests, linters, govulncheck and npm audit must pass. Actions are pinned by commit, with read-only permissions by default. |
| M-31 | **Traceable image.** Deployed by digest, with build provenance. |
| M-32 | **Operator checklist** in the README: hardware-key or passkey MFA on the Cloudflare account and identity provider; Access cookie set to HttpOnly; Cloudflare features that inject scripts turned off for this hostname; short Bitwarden vault timeout and *master password re-prompt* on the ShellHatch item; DSM firewall rule that limits the container to SSH and HTTPS; an SSH password used nowhere else and kept outside the Bitwarden vault that holds the passkey; two-factor login in DSM for the same account, because DSM accepts the same password; bracketed paste turned on in the NAS shell. |
| M-33 | **`Cache-Control: no-store`** on every page and API response. |
| M-34 | **Cookies alone never open a running terminal.** Attaching also needs one of two secrets that are not cookies. (1) A *reconnect key*: 256 random bits, given to the tab over the WebSocket, replaced at every attach, and kept in that tab's `sessionStorage`. It makes refresh and reconnect work without a prompt. (2) A *passkey ticket*: returned in the response body of a successful passkey check, valid for 2 minutes. Signing in yields one too, so there is no second prompt right after login. The server keeps only hashes. Secrets travel in the first WebSocket message, never in a URL. The terminal list shows only ID and start time, no titles. |

## 9. Tests

Each ID will appear in the name or comment of the tests that implement it, so
that CI can check that none is missing.

| ID | Test | Level |
|---|---|---|
| V-01 | JWT refused: missing, duplicated, wrong signature, `none`, HS256, wrong issuer, wrong audience, expired, not yet valid, `org` type, no email, other email. Accepted: valid one. Applied to **every** registered route and the upgrade. | Unit, integration |
| V-02 | Start-up fails for each missing or invalid setting. 503 when keys cannot be fetched. Key rotation works. Junk tokens cause at most one key fetch per 30 seconds. | Unit, integration |
| V-03 | From another device on the LAN: the port is closed, or answers only with a refusal. | Manual, on the NAS |
| V-04 | Each private route and asset refuses a request that has Access but no session. | Integration |
| V-05 | Passkey login refused: no user verification, wrong origin, wrong RP ID, reused or expired challenge, unknown credential, revoked credential. Synced passkey accepted. | Unit, browser |
| V-06 | Cookie flags, new ID at login, idle and absolute timeout, output and heartbeats do not extend a session, a session from another Access user is refused. | Unit, integration |
| V-07 | WebSocket closes on Access expiry, idle timeout, absolute timeout and missing heartbeats. | Integration |
| V-08 | Unknown or foreign terminal ID refused with the same answer. A second attach disconnects the first. | Integration |
| V-09 | Logout ends all sessions, WebSockets and SSH connections. A detached terminal closes on time. Terminal text is gone from the page. | Integration, browser |
| V-10 | Setup code: valid once, refused when reused, expired (15 minutes), replaced by a newer code, or absent. Ticket bound to one browser. Admin socket permissions. | Unit, integration |
| V-11 | Limits trigger, then recover without help. One client address cannot block another. | Unit |
| V-12 | Recovery: old passkey works until the new one has signed in, then is refused. All sessions end. An interruption at each step leaves exactly one working passkey. | Unit, integration, browser |
| V-13 | Wrong SSH host key refused, and the password prompt never appears. Target cannot be set by a request. | Integration |
| V-14 | The running container is non-root, read-only, without capabilities or extra mounts, and its port is bound to loopback. | CI on the built image and compose file |
| V-15 | State-changing requests and upgrades refused with a foreign, `null` or missing `Origin`. | Integration |
| V-16 | Exact headers on every response. Full use of the app causes no CSP violation in Chromium, Firefox and WebKit. | Integration, browser |
| V-17 | Hostile output: queries during replay, clipboard sequence, long title, title with HTML and direction characters, `javascript:` link. | Unit, browser |
| V-18 | Ctrl+C with and without a selection. Multi-line Ctrl+V keeps its line breaks, is bracketed when supported, and runs nothing before Enter. Hidden end-of-paste marker removed. | Unit, browser |
| V-19 | Password is not echoed, not in scrollback, not on disk. Typed-ahead input does not reach the shell. | Integration |
| V-20 | A full login with marker values for every secret. None appears in the logs. Login success and failure do appear. Line breaks are escaped. | Integration |
| V-21 | Oversized messages, slow requests, too many terminals and endless output stay within limits. | Integration |
| V-22 | The SSH budget stops further tries before the threshold, then recovers. | Unit |
| V-23 | CI fails on known vulnerabilities, lock file changes that do not match, and unpinned images or actions. Image provenance can be verified. | CI |
| V-24 | Attaching to a running terminal with valid cookies only is refused. A wrong, replaced or other terminal's reconnect key is refused, and so is an expired or reused passkey ticket. Refresh and reconnect in the same tab need no prompt. | Integration, browser |

## 10. Accepted risks

**Accepted by the user on 2026-12-28.** R-01, R-02 and R-07 matter most. R-03 was
reduced with M-34 before it was accepted.

| ID | Risk | Why it is accepted | What limits it |
|---|---|---|---|
| R-01 | **Cloudflare can read everything, including the SSH password**, and could change the page. | It follows from the chosen route. Encrypting in the browser would not help, because Cloudflare also delivers the JavaScript that would do it. | M-32. Alternative: SSH over a VPN. |
| R-02 | Malware on the client PC controls whatever the user can do while signed in. | No web application can prevent this. | Short timeouts, logout. |
| R-03 | A thief with both cookies can see that terminals exist, end them, and try SSH passwords within the budget of M-25. A thief who **also** copies the tab's `sessionStorage` can use a running shell until a timeout. | Reconnecting without a prompt needs some secret in the browser. | M-34, 30 minutes idle, HttpOnly, visible takeover, logout. |
| R-04 | Root on the NAS can do anything, including issue a setup code. | Root already owns everything ShellHatch protects. | – |
| R-05 | A kernel flaw allows escape. DSM uses old kernels and an old Docker version. | Only Synology can update these. | M-26. Keep DSM updated. |
| R-06 | Pasted lines run at once in a program without bracketed paste. | Required: no confirmation dialog. | Bracketed paste where supported. The README explains how to turn it on in the NAS shell. |
| R-07 | The passkey is as safe as the Bitwarden vault. An unlocked vault may be enough to sign in (F-9). ShellHatch only sees the claim "user verified". | One synced passkey without attestation is a requirement. | The SSH password is still needed for a new shell, provided it is not in the same vault. M-32. |
| R-08 | Copies of the password may stay in process memory for a while. The Go SSH library takes it as a string, which cannot be wiped. | Unavoidable without writing our own SSH code. | No core dumps, non-root, no shell in the image. |
| R-09 | After a revocation in Cloudflare, an open WebSocket can live up to 3 more minutes. | Closing sooner needs more frequent heartbeats. | M-07. |
| R-10 | A program on the NAS can print a convincing fake prompt. | Every terminal has this. | M-20. |
| R-11 | A new flaw or hidden backdoor in a dependency. | Cannot be excluded. | M-26, M-29, M-30. |
| R-12 | No access when Cloudflare or the internet connection is down, or when ShellHatch restarts (sessions live in memory). | Simplicity, and nothing secret on disk. | SSH on the LAN stays available. |

## 11. Change log

| Date | Change |
|---|---|
| 2026-12-28 | First version, before any code. |
| 2026-12-28 | Added M-34, V-24 and E10: a running terminal cannot be opened with cookies alone. Reduced T-05 and R-03. Extended M-32. Approved. |
