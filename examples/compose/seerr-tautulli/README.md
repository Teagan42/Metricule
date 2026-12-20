# Seerr and Tautulli sidecars

Seerr and Tautulli, each with a Metricule sidecar that reads the application's SQLite
database, and Prometheus scraping both. Together they reproduce the Seerr and Tautulli
metrics that [ajanis/varken](https://github.com/ajanis/varken) exposes, under Varken's
names.

| File | Purpose |
|---|---|
| `compose.yaml` | Tautulli, Seerr, one sidecar each, Prometheus |
| `prometheus.yml` | Scrapes both sidecars and restores Varken's two `_count` names |

The metric configurations are [`examples/tautulli`](../../tautulli/README.md) and
[`examples/seerr`](../../seerr/README.md), mounted read-only. Their READMEs list exactly
which Varken metrics and labels are reproduced.

## Run

```console
$ docker compose up -d
$ curl -s localhost:9713/metrics | grep '^varken_tautulli_streams'
varken_tautulli_streams{server="1",type="current_stream_stats"} 0
$ curl -s localhost:9714/metrics | grep '^varken_overseerr_total'
varken_overseerr_total{type="Request_Counts"} 0
```

Finish each application's setup wizard first (Tautulli at <http://localhost:8181>, Seerr
at <http://localhost:5055>). Until an application has created its database, its sidecar
exits at startup with `database file is absent` and Compose restarts it. It stays up once
the file exists. After that, a database that goes missing fails collections, and they
recover when it returns.

Prometheus is at <http://localhost:9090>.

## Why the sidecar shares the volume read-write

Both applications run SQLite in WAL mode. A WAL reader must open the `-shm` index beside
the database, and creates it if it does not exist, even on a read-only connection. The
sidecar therefore mounts the config volume read-write and runs as the uid that owns the
files. The adapter still opens every connection with `mode=ro` and `query_only`, so it
cannot write the database (AD-007).

Both images default to uid and gid 1000. If you run Tautulli with another `PUID` or
`PGID`, set the same values for Compose, because the sidecars read them too:

```console
$ PUID=1001 PGID=1001 docker compose up -d
```

## Adapting to an existing deployment

Copy the sidecar service next to your existing Tautulli or Seerr service and point its
volume at the same host directory the application uses:

```yaml
metricule-tautulli:
  image: ghcr.io/teagan42/metricule:v0.10.1
  command: ["serve", "--config", "/etc/metricule/metricule.yaml"]
  user: "1000:1000"
  read_only: true
  volumes:
    - ./metricule-tautulli.yaml:/etc/metricule/metricule.yaml:ro
    - /srv/tautulli:/config
```

In Kubernetes, the same shape is a second container in the application's pod. Mount the
application's volume at the path the config expects and set `runAsUser` and `runAsGroup`
to the application's uid and gid.

## Teardown

```console
$ docker compose down -v
```

`-v` deletes the Tautulli and Seerr config volumes along with Prometheus data. Omit it
to keep them.
