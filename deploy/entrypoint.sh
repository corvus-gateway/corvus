#!/bin/sh
# Runs corvus-control as an unprivileged user: uid/gid 10001 by default, or PUID/PGID.
#
# Started as root (the default — e.g. `docker compose up` with a ./data bind mount that
# Docker created as root), it first makes the data directory writable for that user and
# then drops privileges, keeping only CAP_NET_BIND_SERVICE so the gateway can bind ports
# 80/443 also with `network_mode: host`, where the host's
# net.ipv4.ip_unprivileged_port_start (usually 1024) applies. In Docker's bridge networks
# the container namespace already allows it (ip_unprivileged_port_start=0).
#
# Started with `user: "…"` (hardened compose), it runs directly and PUID/PGID are ignored.
set -e
if [ "$(id -u)" = "0" ]; then
  uid="${PUID:-10001}"
  gid="${PGID:-10001}"
  case "$uid$gid" in
    *[!0-9]*) echo "corvus: PUID and PGID must be numbers" >&2; exit 1 ;;
  esac
  # Refuse >10 digits first so shell arithmetic never sees an out-of-range integer.
  if [ "${#uid}" -gt 10 ] || [ "${#gid}" -gt 10 ]; then
    echo "corvus: PUID and PGID must be between 1 and 2147483647" >&2; exit 1
  fi
  # compared as numbers: setpriv, su-exec and chown read PUID=00 as uid 0 too
  if [ "$uid" -eq 0 ] || [ "$gid" -eq 0 ]; then
    echo "corvus: PUID/PGID 0 (root) is not allowed" >&2; exit 1
  fi
  if [ "$uid" -gt 2147483647 ] || [ "$gid" -gt 2147483647 ]; then
    echo "corvus: PUID and PGID must be between 1 and 2147483647" >&2; exit 1
  fi
  # Strip leading zeros without shell arithmetic (which reads 010 as octal).
  # Run after the zero check so 00/0 is still refused and the result is never empty.
  while [ "${uid#0}" != "$uid" ]; do uid=${uid#0}; done
  while [ "${gid#0}" != "$gid" ]; do gid=${gid#0}; done
  data="${CORVUS_DATA_DIR:-/data}"
  mkdir -p "$data"
  owner=$(stat -c %u:%g "$data")
  if [ "$owner" != "$uid:$gid" ]; then
    echo "corvus: setting owner of $data to $uid:$gid"
    if ! chown -R "$uid:$gid" "$data"; then
      echo "corvus: cannot change owner of $data from $owner to $uid:$gid" >&2
      cur_uid=${owner%:*}
      cur_gid=${owner#*:}
      if [ "$cur_uid" != "0" ] && [ "$cur_gid" != "0" ]; then
        echo "corvus: set PUID=$cur_uid PGID=$cur_gid to match the current owner, or run on the host: sudo chown -R $uid:$gid <the folder mounted at $data>" >&2
      else
        echo "corvus: run on the host: sudo chown -R $uid:$gid <the folder mounted at $data>" >&2
      fi
      exit 1
    fi
  elif [ -n "$(find "$data" \( ! -user "$uid" -o ! -group "$gid" \) -print -quit 2>/dev/null)" ]; then
    # The directory itself is right but something inside is not (files copied back in as
    # root, for example): Corvus could not read its own keys. Not fatal when a file cannot
    # be changed (a read-only mount below the data directory).
    echo "corvus: setting owner of files in $data to $uid:$gid"
    chown -R "$uid:$gid" "$data" || echo "corvus: some files in $data could not be changed" >&2
  fi
  # Keeping CAP_NET_BIND_SERVICE (bit 10) while dropping the rest of the bounding set needs
  # CAP_SETPCAP (bit 8). Both are there by default; with cap_drop: ALL neither is, and with
  # only some capabilities added back setpriv would fail, so su-exec is used instead.
  bnd=$(awk '/^CapBnd:/ {print $2}' /proc/self/status)
  if [ $((0x$bnd & 0x500)) -eq $((0x500)) ]; then
    exec setpriv --reuid="$uid" --regid="$gid" --clear-groups \
      --bounding-set=-all,+net_bind_service --inh-caps=-all,+net_bind_service \
      --ambient-caps=-all,+net_bind_service \
      /usr/local/bin/corvus-control "$@"
  fi
  exec su-exec "$uid:$gid" /usr/local/bin/corvus-control "$@"
fi
# Started as a non-root user (`user:` in the compose file): a data directory that exists but
# cannot be written stops here with one line, instead of corvus-control failing at its first
# write on a subfolder or on corvus.db in the directory itself. A missing directory is left to
# corvus-control.
data="${CORVUS_DATA_DIR:-/data}"
if [ -e "$data" ] && [ ! -w "$data" ]; then
  echo "corvus: $data is not writable for uid $(id -u) gid $(id -g) (it belongs to $(stat -c %u:%g "$data")). On the host run: sudo chown -R $(id -u):$(id -g) <the folder mounted at $data> (see https://corvusgateway.org/docs/reference/hardened/)" >&2
  exit 1
fi
exec "${CORVUS_BIN:-/usr/local/bin/corvus-control}" "$@"
