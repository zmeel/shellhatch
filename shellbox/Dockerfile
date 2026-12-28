# The shell box: a complete shell, and an SSH server that needs no root.
FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979

# The base image names the Debian snapshot it was made from. Using that same
# snapshot pins every package, and updating the digest above updates them all.
RUN set -eu; \
    sources=/etc/apt/sources.list.d/debian.sources; \
    sed -i -e '/^URIs:/d' -e 's|^# \(http://snapshot\.debian\.org/.*\)|URIs: \1\nCheck-Valid-Until: no|' "$sources"; \
    test "$(grep -c '^URIs: http://snapshot' "$sources")" = 2; \
    apt-get update; \
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        bash-completion ca-certificates curl dnsutils git iputils-ping jq less nano ncurses-term \
        openssh-client openssh-server procps rsync tmux vim-tiny whois; \
    rm -rf /var/lib/apt/lists/* /etc/ssh/ssh_host_*

COPY sshd_config /etc/shellbox/sshd_config
COPY setup-login start-shell-box /usr/local/bin/
# Files that were unpacked on a NAS can have any permissions.
RUN chmod 644 /etc/shellbox/sshd_config && chmod 755 /usr/local/bin/setup-login /usr/local/bin/start-shell-box

# The accounts live on the login volume, which the shell cannot write to.
RUN set -eu; \
    mkdir /login /home/box; \
    cp /etc/skel/.bashrc /etc/skel/.profile /home/box/; \
    chown -R 28722:28722 /home/box; \
    chmod 700 /home/box; \
    ln -sf /login/shadow /etc/shadow; \
    ln -sf /login/passwd /etc/passwd

VOLUME ["/login", "/home/box"]
# Not the usual 1000: the kernel counts the processes of all containers with the
# same number together, and a busy one would keep the shell box from starting.
USER 28722:28722
EXPOSE 2222
CMD ["start-shell-box"]
