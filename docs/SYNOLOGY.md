# ShellHatch on a Synology NAS

ShellHatch was first built for a Synology NAS. Follow the
[installation in the README](../README.md#installation), with these differences.

## Before you begin

- Install **Container Manager** 24.0.2-1542 or newer. With an older version, write
  `docker-compose` instead of `docker compose` in every command.
- Turn on SSH under **Control Panel → Terminal & SNMP**. Reach it from your own network
  only.
- Use `/volume1/docker` instead of `/opt`.
- Port 8080 is often taken. Choose another with `SHELLHATCH_PORT` in `.env`, and use it
  in the route of your tunnel too.
- Always write `sudo` before `git pull`. Without it, Git refuses the folder.

## Firewall

The DSM firewall also filters what containers send. If you use it, add a rule under
**Control Panel → Security → Firewall**, above any rule that denies access:

| Field | Value |
|---|---|
| Source | `10.213.76.0`, subnet mask `255.255.255.0` |
| Ports | 53, 443, 2222, and the SSH ports of your servers, usually 22 |
| Action | Allow |

Without it you see "ShellHatch cannot reach Cloudflare to check your sign-in" or "The
shell box does not answer".

## Good to know

- *"Your kernel does not support pids limit"* is fine: there is a second limit that DSM
  does know. A warning about memory is not fine.
- The bash of DSM runs pasted lines at once. The README explains under
  [Using it](../README.md#using-it) how to change that.
- Building can seem to hang for minutes. Add `--progress plain` to see what it does.

## Safety

New files in a shared folder get the permissions of that folder, often with read access
for everyone. The `chmod` from the installation changes that for `.env`. Check it with:

```bash
sudo /usr/syno/bin/synoacltool -get .env
```

It must say *It's Linux mode*.

- [ ] DSM asks for a second factor when you log in.
- [ ] Only your own administrator account can write to the shared folder `docker`.
- [ ] DSM and Container Manager are up to date.
