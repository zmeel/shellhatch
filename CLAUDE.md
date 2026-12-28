# ShellHatch: rules for every session

ShellHatch is a web terminal for a Linux server with Docker, such as a Synology
NAS. Nothing may depend on Synology alone. It leads to a *shell
box*: a separate container with a complete shell, from which the user connects
with `ssh` to other servers. One user. A hijacked terminal exposes every server
with an open connection, so security comes before convenience, and convenience
before looks.

Read first: `docs/THREAT_MODEL.md` and `docs/IMPLEMENTATION_PLAN.md`.

## Way of working

- Follow the steps in the implementation plan. Each step ends with working,
  tested code and `make check` passing.
- The mockup in `web/mockup` is approved. The real interface follows it.
- Update the threat model in the same commit as any change to a route,
  dependency, trust boundary, timeout, stored value or login step.
- Ask when a requirement is unclear. Never guess about security.
- Never weaken a check, test, linter rule or the CSP to make something work.

## Code quality

- Descriptive names, simple control flow, no clever tricks.
- No function longer than 20 lines, counting blank lines and comments. This
  includes tests and callbacks. The linters enforce it; do not add exceptions.
- One responsibility per function.
- Comments explain why, not what.
- Handle every error explicitly. In Go, wrap errors with context.
- Write TypeScript tests flat, without `describe` blocks. In Go, put large test
  tables in package variables.
- Avoid new dependencies. A new one needs a reason in the implementation plan.
- Pin everything: lock files, base images by digest, CI actions by commit.

## Security rules

Login
- Three steps, never skipped: Cloudflare Access, passkey, shell box password.
- Verify the Access JWT on **every** HTTP request and WebSocket upgrade:
  signature (RS256), issuer, audience, expiry, `type` and email. Read it only
  from the `Cf-Access-Jwt-Assertion` header.
- Fail closed. Missing configuration or keys means refusing everything. There is
  no development mode or bypass; tests use their own keys.
- Passkey is the only ShellHatch login, with user verification required. No
  passwords, TOTP, email or recovery codes. Never require a second passkey.
- Setup codes are created only through the local admin socket: one use, 15
  minutes. Recovery keeps the old passkey until the new one has signed in.
- Never write our own cryptography.

Sessions and requests
- Every route is private unless it is on the explicit public list.
- Cookies: `__Host-`, `Secure`, `HttpOnly`, `SameSite=Strict`. New session ID at
  login. Idle and absolute timeouts.
- Check `Origin` exactly on every state change and WebSocket upgrade. A missing
  `Origin` is a refusal. Reads never change state.
- Close a WebSocket when its Access token or ShellHatch session ends.
- Cookies alone never open a running terminal: also require a reconnect key or a
  passkey ticket (M-34). Always check that the terminal belongs to the user.
- Rate limits recover by themselves. Nothing may lock the user out for good.

Shell box and SSH
- ShellHatch and the shell box are two containers that share no volume, socket or
  process. Nothing in the shell box is trusted. ShellHatch itself has no shell.
- The shell box publishes no port and accepts SSH only on the internal network.
- Its password hash and host key are not writable from the shell. No default
  password, no `sudo`, no SSH keys included.
- Target and host key come from the configuration only. No trust on first use.
- Check the host key before asking for the password.
- ShellHatch holds no SSH key or password of its own. The user's password stays
  in memory only while logging in.

Logs
- Never log passwords, keystrokes, terminal output, setup codes, cookies, tokens
  or keys. Log the shell box username only after a successful login.
- Log every successful and failed login, with fixed fields only.

Browser
- CSP without `unsafe-inline`, `unsafe-eval` or external hosts. No inline `style`
  attributes or `<style>` elements in our own markup.
- No HTML from strings (`innerHTML` and similar). Use `textContent`.
- Treat terminal output, titles, links and pasted text as hostile.
- No external fonts, images or scripts.

Containers (both)
- Non-root, read-only filesystem, all capabilities dropped, `no-new-privileges`,
  no `docker.sock`, no host folders. Named volumes only: passkey, shell box login,
  shell box home. Only ShellHatch has a port, on `127.0.0.1`.

## Visual style

- Liquid Glass look in plain CSS. Colours, blur, radius and shadows are defined
  once, in `web/styles/tokens.css`.
- The terminal text area is opaque. Glass floats beside it, never over it. What
  must cover the terminal becomes opaque.
- WCAG 2.2 AA, whatever is behind the glass. `web/test/contrast.test.ts` checks it.
- Respect reduced transparency, reduced motion and increased contrast. Glass can
  be turned off. No continuous animations.
- Original icons only.

## Commands

- `make install` installs the locked npm packages.
- `make -j check` runs everything CI runs, except what needs Docker.
- `make images check-containers` tests both containers. Needs Docker.
- `make check-browser` tests the interface in a real browser. Needs the images.
- `make mockup` builds the static mockup to `web/dist/mockup.html`.
