# ShellHatch implementation plan

Status: **approved on 2026-12-28**, including the shell box and the mockup. Based on the
[threat model](THREAT_MODEL.md). IDs such as M-10, V-12, F-6 and R-03 refer to it.

ShellHatch was first built for one Synology NAS, and this plan still tells that story.
It runs on any Linux server with Docker: read "the NAS" as "your server" (D8).

There are two approval moments:

- **Gate A (passed):** the threat model and this plan.
- **Gate B (passed):** the static mockup, built with `make mockup`.

## 0. What changed: the shell box

You log in to a separate container with a complete shell, and use `ssh` from
there to reach any server. The NAS is just one of those servers.

| | Before | Now |
|---|---|---|
| Login step 3 | SSH login on the NAS | Login on the shell box, with its own username and password |
| Containers | 1 | 2, started together by one compose file |
| Volumes | 1: passkey | 3: passkey, shell box login, shell box home folder |
| Other servers | Not possible | `ssh user@server` from the shell |
| ShellHatch reaches | SSH on the NAS | Only the shell box, over an internal network |

This differs from the original request on two points: two images instead of one,
and three volumes instead of one. No NAS folders are mounted.

**The shell box** is Debian 13 with bash, tab completion, `ssh`, `scp`, `rsync`,
`tmux`, `vi`, `nano`, `less`, `git`, `curl`, `jq`, `dig`, `ping` and `top`. A
prototype passed every check in F-13 and F-14. It measured 340 MB on disk and
used about 2 MB of memory when idle.

It has two limits, both because of the container rules in the original request:

- No `sudo` and no `apt install` while it runs. Extra tools are added to the
  image instead.
- Only the home folder and `/tmp` are writable. The home folder survives restarts
  and updates, `/tmp` does not.

## 1. Decisions

| # | Question | Outcome |
|---|---|---|
| D1 | Accepted risks (threat model, section 10) | Accepted, after reducing R-03: opening a running terminal from another browser or tab asks for the passkey (M-34). |
| D2 | What happens to open terminals when the ShellHatch session **expires**? | Default, not objected to: they stay for 15 minutes. After signing in with the passkey they continue. Logout closes them at once. |
| D3 | How do the images reach the NAS? | The NAS builds both from source, with `docker compose build`. It gets the source with `git`, using a read-only deploy key. No registry and no GitHub token on the NAS. This replaces the earlier default, images published by CI. |
| D4 | Which NAS model, DSM version and phone? | **Open**, but no longer blocking: ShellHatch runs on it, and signing in works on a PC and an iPhone. |
| D5 | One or two containers? | Two, with a complete shell in the shell box. |
| D6 | What does the shell box remember? | The whole home folder, including known servers, history and settings. No SSH keys by default. |
| D7 | Which servers can it reach? | Any server (R-15). |
| D8 | Only for a Synology NAS? | No, for any Linux server with Docker. What only matters for Synology is in its [own guide](SYNOLOGY.md). Still one user per installation, and always behind Cloudflare Access. |

### Defaults

| Setting | Default |
|---|---|
| ShellHatch session | 30 minutes without input, 12 hours at most |
| Detached terminal | Closes after 15 minutes |
| Terminals at once | 8 |
| Shell box login | 3 tries per terminal, 5 failures per 10 minutes in total |
| Same terminal in two browsers | The newest one takes over, the other shows a message |
| RP ID | The full hostname of ShellHatch |
| Restart or update | Ends all sessions and terminals. The passkey, shell box login and home folder stay. |

## 2. Design choices worth knowing

These follow from the research and are not obvious from the requirements.

1. **Setup codes go through a local socket.** `docker exec shellhatch shellhatch
   setup-code` asks the running server for a code. Nothing secret reaches the
   disk, and restarting the server cancels the code.
2. **Passkey data is one JSON file**, replaced atomically. A database would be an
   extra dependency for one record.
3. **`SameSite=Strict` has a side effect.** After signing in at Cloudflare, the
   browser arrives from another site and does not send the ShellHatch cookie. The
   login page therefore first asks `GET /api/session`, and goes straight to the
   terminal when you are still signed in.
4. **The passkey request names no specific passkey.** This lets the browser offer
   both Bitwarden and "use a phone" with a QR code. When the Bitwarden extension
   answers first, choose its option to use another device.
5. **Ctrl+V uses the browser's own paste event**, so there is no clipboard
   permission prompt. A right-click and the Paste key on touch screens have no such event,
   so there the browser may ask for permission. As in PuTTY, selecting text copies
   it and a right-click pastes (R-19).
6. **Glass and terminal never overlap.** The bars float beside the text area. A
   dialog or menu that must cover the terminal turns opaque, so output never
   forces the blur to redraw.
   The same goes for real light refraction: only the login card uses it, and only
   in browsers that support it.
7. **xterm.js needs a small adapter for the strict CSP** (F-6), about 20 lines,
   covered by V-16. If it ever breaks, colours fail, not security.
8. **The 20-line limit counts every line** between the start and end of a
   function, including blank lines and comments. It also applies to test
   callbacks, so tests are written flat, without large `describe` blocks.

## 3. Components

```
cmd/shellhatch/        start-up, and the setup-code and healthcheck commands
internal/config/       read and validate settings, refuse incomplete ones
internal/access/       Cloudflare Access JWT verification
internal/passkey/      registration, sign-in, recovery, record storage
internal/setupcode/    one-time codes and tickets
internal/session/      sessions, cookies, timeouts
internal/ratelimit/    recovering limits
internal/sshlogin/     shell box login: prompts, host key, SSH connection
internal/terminal/     running terminals, scrollback, attach and detach
internal/httpserver/   routes, middleware, security headers, WebSocket
internal/admin/        local socket
internal/audit/        login log with fixed fields
web/                   TypeScript, CSS, icons
shellbox/              image, sshd settings and the setup-login command
test/                  integration and browser tests
```

Every request passes these checks, in this order:
**Access JWT → rate limit → Origin → session → handler.**

### Dependencies

| Part | Direct dependencies | Why |
|---|---|---|
| Go | `go-webauthn/webauthn` | Passkeys |
| | `coreos/go-oidc` | JWT verification; also the library in Cloudflare's own example |
| | `golang.org/x/crypto` | SSH |
| | `coder/websocket` | WebSocket, no dependencies of its own |
| Browser | `@xterm/xterm`, `@xterm/addon-fit` | Terminal, no dependencies of their own |
| Build and test only | TypeScript, esbuild, ESLint, typescript-eslint, playwright-core, axe-core, golangci-lint, govulncheck | Unit tests use the test runners built into Go and Node. The browser tests need a real browser, and axe-core finds accessibility mistakes that are easy to overlook. |

The four Go libraries bring in 12 more modules, mostly through go-webauthn.
TypeScript stays on 6.0 for now, because typescript-eslint does not support 7 yet.

### Settings

| Variable | Example |
|---|---|
| `SHELLHATCH_ORIGIN` | `https://shell.example.com` |
| `SHELLHATCH_RP_ID` | `shell.example.com` |
| `SHELLHATCH_ACCESS_TEAM_DOMAIN` | `https://yourteam.cloudflareaccess.com` |
| `SHELLHATCH_ACCESS_AUDIENCE` | the application's AUD tag |
| `SHELLHATCH_ACCESS_EMAIL` | `you@example.com` |
| `SHELLHATCH_SSH_ADDRESS` | `shellbox:2222` |
| `SHELLHATCH_SSH_HOST_KEY` | `ssh-ed25519 AAAA…` |
| Timeouts and limits | optional, defaults above |

All except the last row are required. None of them is a secret. The shell box
password is not a setting: the `setup-login` command asks for it and stores only a
hash. The same command prints the line for `SHELLHATCH_SSH_HOST_KEY`.

### Shell box image

OpenSSH from Debian does the login; there is no code of our own in between. The
base image is pinned by digest. The packages come from the dated Debian snapshot
that this base image names, so a build can be repeated. A weekly update proposal
for the digest moves both. Security fixes in Debian therefore arrive with the next
base image, usually within a few weeks.

## 4. Steps

Progress: steps 1 to 10 are done, and so is the review of step 12. Step 11 is
under way: ShellHatch runs on your NAS, and you can sign in through all three steps.
The checklist in the README is still open.

Each step ends with working, tested code, passing linters, and an updated threat
model where the design changed. "Done when" is the check for that step.

| Step | Build | Done when |
|---|---|---|
| **1. Foundation** | `CLAUDE.md` with the quality and security rules, Go and TypeScript projects, linters with the 20-line limit, CI with all checks, dependency updates | CI is green, and a 21-line function in Go and in TypeScript each make it fail |
| **2. Mockup** | Static page: login and terminal, light and dark, desktop and phone, glass on and off, plus a dialog, a menu and a notification. Defines the CSS variables. | Contrast measured, screenshots delivered. **Gate B: your approval** |
| **3. Access** | Settings, JWT verification, key fetch limit, security headers, private-by-default router | V-01, V-02, headers of V-16 |
| **4. Sessions** | Sessions, cookies, timeouts, Origin check, rate limits, login log | V-04, V-06, V-11, V-15 |
| **5. Passkey** | Admin socket, setup codes, registration, sign-in, recovery, storage | V-05, V-10, V-12 |
| **6. Shell box** | Its image and `setup-login`; in ShellHatch: prompts, host key check, attempt budget, connection. Tested against the real shell box. | V-13, V-19, V-22, V-26, V-27, V-28 |
| **7. Terminals** | WebSocket, attach and detach, scrollback, ownership, reconnect keys, limits, heartbeat, logout | V-07, V-08, V-09, V-20, V-21, V-24 |
| **8. Containers** | ShellHatch image, compose file for Synology with both containers and their networks, health checks | V-14, V-23, V-25 |
| **9. Login interface** | Sign-in, setup and recovery pages, error messages | Browser tests with a virtual passkey; accessibility checks |
| **10. Terminal interface** | Tabs, copy and paste, font size, phone layout with extra keys, settings, reconnecting, logout | V-16, V-17, V-18 |
| **11. On your NAS** | README with installation, Cloudflare settings, operator checklist and recovery. You run the checks that need real hardware. | V-03, F-9, F-10 and F-12 settled, full login on PC and phone |
| **12. Final review** | Security review against the threat model. CI check that every V-ID has a test. | No open findings, threat model matches the code |

Steps 3 to 8 do not depend on the look of the interface, so they can continue
while you review the mockup.

## 5. How the main flows work

**Sign in.** Cloudflare Access → login page → passkey → new session ID →
terminal page → for each new tab: host key check, then the shell box username and
password in the terminal → a complete shell → `ssh user@server`.

**First passkey, or recovery.** Run the command on the NAS → open `/setup` →
enter the code → create the new passkey → sign in with it once → only then is the
old passkey removed and are all old sessions and terminals closed. If you stop
halfway, the old passkey keeps working.

**Refresh or lost connection.** The page reconnects by itself and gets the recent
output back, with its SSH connections still open. No password is needed within the
15 minutes.

**Opening a running terminal elsewhere.** In another tab, browser or device, the
page asks for your passkey first. Cookies alone are not enough. Right after
signing in, that sign-in counts.

**Access expires.** The WebSocket closes. The page says so and offers a button to
sign in at Cloudflare again. The terminal waits meanwhile.

**Error messages** always say what happened and what to do. For example: "The shell
box identified itself with an unexpected key, so your password was not requested.
If you removed its login volume and ran `setup-login` again, update
`SHELLHATCH_SSH_HOST_KEY`. Otherwise, do not continue."

## 6. Known uncertainties

| What | Settled in |
|---|---|
| Does Bitwarden really ask who you are when the vault is unlocked? (F-9) | Settled: only with *master password re-prompt* on the item, which is on the checklist in the README. |
| Does the memory limit work on your NAS? (F-10) | Step 11. The process limit did not, and got a replacement. |
| Does QR sign-in work with your phone and Bitwarden? (F-12) | Step 11, sooner if you can try it |
| Do the build tools run on the kernel of your NAS? (F-16) | Settled: yes |
| Does the DSM firewall let the shell box reach other servers and the NAS? | Settled: yes, with the firewall rule from the README. Tried with the NAS. |
