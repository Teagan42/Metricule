# with-metricule

An entrypoint wrapper that runs Metricule inside any application's container. It starts
Metricule in the background, then execs the image's original entrypoint and command, so
the application keeps PID 1, its signal handling, and its health check.

Use it when Metricule must share the application's container rather than run as its own
service, for example when the data lives on a volume only one node may attach.

## Add it to an image

Each release attaches the script as `with-metricule.sh`. If the image has no `metricule`
binary, the script downloads the release binary for the container's architecture at
startup and checks it against the release's `.sha256` file. No build step is needed
beyond adding the script:

```dockerfile
FROM tautulli/tautulli:latest

ADD --chmod=0755 https://github.com/teagan42/metricule/releases/latest/download/with-metricule.sh \
    /usr/local/bin/with-metricule
COPY metricule.yaml /etc/metricule/metricule.yaml
ENV METRICULE_DATABASE=/config/tautulli.db

# Prepend the wrapper to the upstream ENTRYPOINT. Setting ENTRYPOINT clears the
# inherited CMD, so restate it.
ENTRYPOINT ["/usr/local/bin/with-metricule", "./start.sh"]
CMD ["python", "Tautulli.py", "--datadir", "/config"]
```

`docker image inspect --format '{{.Config.Entrypoint}} {{.Config.Cmd}}' <image>` prints
the values to restate. When the image has no entrypoint, put its command after
`with-metricule` instead.

Copying the binary in at build time works too, and skips the download:

```dockerfile
COPY --from=ghcr.io/teagan42/metricule:0.10.1 /usr/local/bin/metricule /usr/local/bin/metricule
```

The [Tautulli](../tautulli/Dockerfile) and [Seerr](../seerr/Dockerfile) images are built
this way.

## Wrap a stock image without building

Mount the script and the configuration, and override the entrypoint. Invoking the
script through `sh` means the mounted file needs no executable bit. In Compose:

```yaml
services:
  tautulli:
    image: tautulli/tautulli:latest
    entrypoint: ["sh", "/with-metricule", "./start.sh"]
    command: ["python", "Tautulli.py", "--datadir", "/config"]
    environment:
      METRICULE_DATABASE: /config/tautulli.db
    volumes:
      - ./with-metricule.sh:/with-metricule:ro
      - ./metricule.yaml:/etc/metricule/metricule.yaml:ro
      - tautulli-config:/config
    ports:
      - "9713:9713"
```

With `docker stack deploy`, Swarm `configs:` deliver both files without a bind mount.

## Variables

| Variable | Default | Purpose |
|---|---|---|
| `METRICULE_ENABLED` | `true` | `false`, `0`, or `no` runs only the application |
| `METRICULE_CONFIG` | `/etc/metricule/metricule.yaml` | Configuration file or directory |
| `METRICULE_DATABASE` | unset | SQLite file to wait for before starting; Metricule runs as its owner |
| `METRICULE_USER` | unset | Numeric `uid:gid` to run Metricule as, overriding the database owner |
| `METRICULE_VERSION` | `latest` | Release to download, such as `0.10.1` or `v0.10.1` |
| `METRICULE_HOME` | `/tmp/metricule` | Directory the downloaded binary is kept in |
| `METRICULE_RELEASES_URL` | `https://github.com/teagan42/metricule/releases` | Download base, for a mirror |

A `metricule` binary already on `PATH` always wins. `METRICULE_VERSION`, `METRICULE_HOME`,
and `METRICULE_RELEASES_URL` apply only when there is none.

## Behavior

- **Download.** Runs once per container start, so `latest` picks up new releases on
  restart. A failed download or checksum mismatch is retried with backoff capped at
  60 seconds. If a copy is already in `METRICULE_HOME`, from an earlier start or a
  mounted volume, it is used while the network is unavailable. Downloading needs `curl`
  or `wget`, plus `sha256sum`. Without them, or on an architecture other than `amd64`
  or `arm64`, the wrapper logs why and runs only the application.
- **User.** When the container runs as root, Metricule runs as `METRICULE_USER`, else as
  the owner of `METRICULE_DATABASE`, dropping privileges with `gosu`, `su-exec`,
  `s6-applyuidgid` (linuxserver.io images), or util-linux `setpriv`. BusyBox `setpriv`
  cannot change users, so it is skipped. SQLite in WAL mode makes every reader create the `-shm` file if it is
  missing, and a root-owned `-shm` locks the application out of its own database, so the
  wrapper refuses to run as root against a database root does not own. With neither
  variable set, Metricule runs as root. A non-root container runs Metricule as its own
  user.
- **Restarts.** If Metricule exits, it is restarted with backoff capped at 60 seconds.
  Metricule never stops the application. When the application exits, the container stops
  and Metricule with it.
- **Misconfiguration.** A missing application command or a malformed `METRICULE_USER`
  exits with status 2 before the application starts, so the mistake is not silent.

## Limitations

- Only Linux `amd64` and `arm64` binaries are released.
- Images without a shell, such as distroless ones, cannot run the script.
- The download trusts the release host over TLS. The checksum comes from the same host,
  so it catches corruption, not a compromised host. Pin `METRICULE_VERSION`, or copy the
  binary in at build time, for reproducible containers.
