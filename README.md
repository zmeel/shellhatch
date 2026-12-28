# ShellHatch

A web terminal for one person, on a Synology NAS. You sign in with a passkey and
get a complete shell in a separate container, the *shell box*. From there you
connect to your NAS and other servers with `ssh`.

```
browser → Cloudflare Access → cloudflared on the NAS → ShellHatch → shell box → ssh → your servers
```

You log in in three steps: Cloudflare Access, your passkey, and the username and
password of the shell box.

- [Threat model](docs/THREAT_MODEL.md): what can go wrong, and what is done about it
- [Implementation plan](docs/IMPLEMENTATION_PLAN.md): how it works inside

## What you need

- A Synology NAS with Container Manager, and `cloudflared` running on the NAS itself
- A domain on Cloudflare, with Zero Trust turned on
- Bitwarden, or another place for a passkey
- SSH access to the NAS for the installation, from your own network

## Installation

### 1. Get the source

The repository is private, so the NAS needs its own key to read it. Log in to the NAS
with SSH and make one:

```bash
sudo mkdir -p -m 700 /root/.ssh
```

```bash
sudo ssh-keygen -t ed25519 -N "" -C "ShellHatch on the NAS" -f /root/.ssh/shellhatch
```

```bash
sudo cat /root/.ssh/shellhatch.pub
```

On GitHub, open **Settings → Deploy keys → Add deploy key** in this repository and
paste that line. Leave **Allow write access** off. Then:

```bash
cd /volume1/docker
```

```bash
sudo git clone -c core.sshCommand="ssh -i /root/.ssh/shellhatch -o IdentitiesOnly=yes" git@github.com:zmeel/shellhatch.git
```

The first time, `ssh` asks if you trust GitHub. Only answer `yes` if it shows
`SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU`, the
[fingerprint that GitHub publishes](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/githubs-ssh-key-fingerprints).

```bash
cd shellhatch
```

```bash
sudo cp .env.example .env
```

All commands below run in this folder. The next steps tell you what to put in `.env`.
You can edit it with `sudo vi .env`.

### 2. Build the images

```bash
sudo docker compose build
```

This downloads the build tools, about 200 MB, and needs roughly 2 GB of disk space
and 1 GB of free memory. It can take several minutes. Building stops if a download
is not exactly the version that was tested.

If the NAS does not know `docker compose`, update Container Manager to 24.0.2-1542
or newer, or write `docker-compose` in every command.

### 3. Set the shell box login

```bash
sudo docker compose run --rm setup-login
```

Choose a username and a long password, such as five or more random words. The minimum
is 12 characters. A hostile program in the shell box can copy the hash of this
password and try to crack it, so never use it anywhere else, such as for DSM or your
servers. Do not keep it in the same Bitwarden vault as the passkey. Copy
the line that starts with `SHELLHATCH_SSH_HOST_KEY=` to `.env`.

### 4. Set up Cloudflare

Protect the address first, and only then connect it to the NAS.

1. **Zero Trust → Access controls → Applications → Create new application →
   Self-hosted and private.** Add your public hostname, such as
   `shell.example.com`. Add a policy with the action *Allow* that includes only
   your own email address.
2. In the same application, open the tab **Additional settings** (or **Advanced
   settings**), scroll down to **Cookie settings** and turn on **HttpOnly**. Leave
   *SameSite* alone.
3. Copy the **Application Audience (AUD) Tag** of the application to
   `SHELLHATCH_ACCESS_AUDIENCE`, and your team domain to
   `SHELLHATCH_ACCESS_TEAM_DOMAIN`.
4. In your tunnel, choose **Add route → Published application** and enter your
   hostname, with `http://127.0.0.1:8080` as the service URL.
5. Edit that route, open the additional settings and turn on **Protect with Access**
   under **Access**, with your team name and the AUD tag. `cloudflared` then checks
   every request too, before ShellHatch does.
6. Fill in the other lines of `.env`: the address, and your email address exactly as
   you use it at Cloudflare.

### 5. Start

```bash
sudo docker compose up --detach
```

```bash
sudo docker compose ps
```

ShellHatch must be *healthy* within a minute. If it is not, the log says which setting is wrong:

```bash
sudo docker compose logs shellhatch
```

### 6. Create your passkey

```bash
sudo docker exec shellhatch shellhatch setup-code
```

Open the address it shows, enter the code, create the passkey in Bitwarden, and
sign in with it once. The code works once, for 15 minutes.

## Before you rely on it

Settings that ShellHatch cannot check for you:

- [ ] Your Cloudflare account and the account you use to sign in at Access are
      protected with a passkey or hardware key. Whoever controls the Cloudflare
      account can read everything you type.
- [ ] Rocket Loader, Email Address Obfuscation, Web Analytics and other Cloudflare
      features that add scripts to pages are off for this hostname.
- [ ] Bitwarden locks itself after a short time, and *master password re-prompt* is on
      for the ShellHatch item.
- [ ] DSM asks for a second factor when you log in.
- [ ] Only your own administrator account can write to the shared folder `docker`.
      Whoever can change the source there decides what the NAS builds and runs.
- [ ] The DSM firewall lets the ShellHatch container (source `10.213.76.16`, mask
      `255.255.255.240`) connect only to ports 53 and 443.

Checks that need your hardware:

- [ ] From another device on your network, `http://NAS-ADDRESS:8080` does not answer,
      or answers only "ShellHatch only accepts requests that come through Cloudflare
      Access".
- [ ] Both containers start. A warning that the kernel does not support a *PIDs limit*
      is fine, because there is a second process limit. A warning about memory is not.
- [ ] You can reach your servers with `ssh` from the shell box.
- [ ] Signing in with your phone works, on the phone itself and by QR code. The QR
      code needs Bluetooth on both devices.
- [ ] With Bitwarden already unlocked, it still asks for your master password when you
      sign in. If it does not, an unlocked vault is enough for the passkey step.

## Using it

| To do | Do this |
|---|---|
| Copy | Select text, then Ctrl+C. Without a selection, Ctrl+C stops the running program. |
| Paste | Ctrl+V. Several lines wait until you press Enter, if the program supports it. The shell does. |
| Leave the terminal with the keyboard | Ctrl+Shift+Space |
| Change text size, theme or glass effect | Menu → Settings |
| Close everything | Menu → Log out |

- On a server with an older bash, such as a Synology NAS, pasted lines run at once.
  Run this there once and log in again (needs bash 4.4 or newer):
  `echo 'set enable-bracketed-paste on' >> ~/.inputrc`
- A refresh or lost connection does not close your terminals. They wait 15 minutes.
- You are signed out after 30 minutes without input, and always after 12 hours.
- Opening a running terminal in another tab or browser asks for your passkey.
- Programs in `tmux` keep running in the shell box, also after logging out.

The shell box has no `sudo`, and only your home folder and `/tmp` can be written to.
Your home folder survives updates. Think twice before you put SSH keys there: every
program you run in the shell box can read them. If you do, use a passphrase.

## When something is wrong

**Lost your passkey.** Get a new setup code, as in step 6. Your old passkey works
until the new one has signed in. Then it is revoked and all its sessions end.

**Forgot the shell box password.** Run step 3 again. The home folder and the host key
stay the same.

**"This may not be your shell box."** The shell box has another key than the one in
`.env`. That is only normal after you removed its login volume and ran `setup-login`
again. Otherwise something else answers in its place: do not continue.

**"ShellHatch only accepts requests that come through Cloudflare Access."** Check
the team domain, AUD tag and email address in `.env`. The log says which one failed.

**Who tried to log in?**

```bash
sudo docker compose logs shellhatch | grep -E "failure|success"
```

**Building fails.** Run the command again if a download failed. If it stops at `npm`
or `node`, the kernel of your NAS may be too old for the build tools.

**"Pool overlaps with other one on this address space."** Another container or your
own network uses the addresses of ShellHatch. Choose others with the last line of
`.env`, such as `SHELLHATCH_NETWORK=10.99.12`.

**"ShellHatch cannot reach Cloudflare to check your sign-in."** The DSM firewall may
block the containers. In **Control Panel → Security → Firewall**, allow the source
`10.213.76.0` with subnet mask `255.255.255.0`, above any rule that denies access. The
containers need the ports 53, 443, 2222 (between ShellHatch and the shell box) and
the SSH ports of your servers, usually 22.

## Updating

Dependabot proposes updates every week. Merge them on GitHub, wait until the latest
commit has a green check mark, and then:

```bash
cd /volume1/docker/shellhatch
```

```bash
sudo git pull
```

```bash
sudo docker compose build
```

```bash
sudo docker compose up --detach
```

The last command closes all terminals. Your settings in `.env` stay. Do not add
`--volumes` to `docker compose down`: that deletes your passkey, login and home
folder.

To go back to the version from before the last `git pull`, run this and then the last
two commands again:

```bash
sudo git reset --hard ORIG_HEAD
```

Old images and build files stay on the disk. This removes the ones that no container
uses, also those of other projects:

```bash
sudo docker builder prune
```

```bash
sudo docker image prune
```

### Updating from ShellHatch itself

Updating over SSH from your own network is safer. From here, you type the `sudo`
password of your NAS in the shell box, where a hostile program could read it (R-14 in
the [threat model](docs/THREAT_MODEL.md)).

You can also log in to the NAS from the shell box and update there. Build first, as
above. The restart then closes your own terminal, and a normal `up` would stop halfway
and leave ShellHatch off. This command continues on the NAS without you. Run it in the
ShellHatch folder, and only after a build without errors:

```bash
sudo sh -c 'nohup docker compose up --detach > /root/shellhatch-update.log 2>&1 < /dev/null &'
```

Wait a minute, refresh the page and sign in again. If ShellHatch does not come back, you
need another way to reach the NAS, such as SSH at home. The log says what went wrong:

```bash
sudo cat /root/shellhatch-update.log
```

## Development

You need Go, Node.js 24 and Docker.

| Command | What it does |
|---|---|
| `make install` | Installs the locked npm packages |
| `make -j check` | Tests, linters and vulnerability checks |
| `make images check-containers` | Builds both images and tests them through `compose.yml` |
| `make check-browser` | Tests everything in a real browser. Needs `make images` first. |

The rules for the code are in [CLAUDE.md](CLAUDE.md).
