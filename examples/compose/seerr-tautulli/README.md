# Seerr and Tautulli with Metricule inside

Seerr and Tautulli images with Metricule built in, plus Prometheus scraping both.
Together they reproduce the Seerr and Tautulli metrics that
[ajanis/varken](https://github.com/ajanis/varken) exposes, under Varken's names.

Metricule runs in the application's own container, not as another service. It reads the
database through the application's volume, so a volume that only one node may attach at
a time, such as a Ceph RBD image with an exclusive lock, is never mapped twice. A separate
exporter service could be scheduled onto another node and would need its own mapping.

| File | Purpose |
|---|---|
| `compose.yaml` | Wrapped Tautulli and Seerr, Prometheus |
| `prometheus.yml` | Scrapes both and restores Varken's two `_count` names |
| [`../../tautulli/Dockerfile`](../../tautulli/Dockerfile) | `tautulli/tautulli` plus Metricule |
| [`../../seerr/Dockerfile`](../../seerr/Dockerfile) | `ghcr.io/seerr-team/seerr` plus Metricule |
| [`../../wrapper/with-metricule.sh`](../../wrapper/with-metricule.sh) | Entrypoint that starts Metricule, then the application |

The metric configurations are [`examples/tautulli`](../../tautulli/README.md) and
[`examples/seerr`](../../seerr/README.md). Their READMEs list exactly which Varken
metrics and labels are reproduced.

## Run

```console
$ docker compose up -d --build
$ curl -s localhost:9713/metrics | grep '^varken_tautulli_streams'
varken_tautulli_streams{server="1",type="current_stream_stats"} 0
$ curl -s localhost:9714/metrics | grep '^varken_overseerr_total'
varken_overseerr_total{type="Request_Counts"} 0
```

Tautulli is at <http://localhost:8181>, Seerr at <http://localhost:5055>, and Prometheus
at <http://localhost:9090>.

For `docker stack deploy`, build and push the images to a registry your nodes can reach,
because Swarm ignores `build`:

```console
$ REGISTRY=registry.example.com/media docker compose build
$ REGISTRY=registry.example.com/media docker compose push tautulli seerr
$ REGISTRY=registry.example.com/media docker stack deploy -c compose.yaml media
```

## How the wrapper works

Each image replaces the upstream entrypoint with `with-metricule`, which:

1. Starts a background loop that waits for the database file, then runs
   `metricule serve` as the file's owner.
2. Execs the upstream entrypoint unchanged (`./start.sh` for Tautulli,
   `docker-entrypoint.sh` for Seerr). The application keeps its PID, its signal
   handling, and its health check.

If Metricule exits, the loop restarts it with backoff capped at 60 seconds. A Metricule
failure never stops the application. When the application exits, the container stops
and Metricule with it. Metricule only reads, so stopping it abruptly is safe.

Metricule runs as the database's owner because SQLite in WAL mode makes every reader
open, and if needed create, the `-shm` file beside the database. A root-owned `-shm`
would lock the application out of its own database. Seerr already runs as `node`.
Tautulli's image starts as root, so the wrapper drops to the owner with `gosu`, and
Tautulli's `PUID` and `PGID` therefore apply to Metricule too. Every connection is
opened read-only (`mode=ro`, `query_only`), so Metricule cannot write the database.

| Variable | Default in the image | Purpose |
|---|---|---|
| `METRICULE_CONFIG` | `/etc/metricule/metricule.yaml` | Configuration file; mount over it to customize |
| `METRICULE_DATABASE` | `/config/tautulli.db`, `/app/config/db/db.sqlite3` | File to wait for and whose owner Metricule runs as |
| `TAUTULLI_API_KEY` | unset | Tautulli only. Enables the [geo labels](../../tautulli/README.md#geo-labels); optional |

[`examples/wrapper`](../../wrapper/README.md) lists every variable the wrapper reads, and
shows how to wrap other images, including stock ones that download Metricule at startup.

Build arguments `TAUTULLI_VERSION`, `SEERR_VERSION`, and `METRICULE_VERSION` pin the
upstream images. They default to `latest`, `latest`, and `0.10.1`. Metricule's image tags
have no `v` prefix.

## Published images

Each Metricule release also publishes both images, built on the upstream's latest
release, for `linux/amd64` and `linux/arm64`:

| Image | Tags |
|---|---|
| `ghcr.io/teagan42/tautulli-metricule` | `<tautulli>-metricule<version>`, `<tautulli>`, `latest` |
| `ghcr.io/teagan42/seerr-metricule` | `<seerr>-metricule<version>`, `<seerr>`, `latest` |

Pin `v2.19.2-metricule0.11.0` style tags in production: they never move. To use them
here instead of building, set `image:` to the published name and drop `build:`.

## Kubernetes

A pod's containers share one volume attachment on one node, so on Kubernetes a sidecar
container in the application's pod also respects a single-attach volume. Use the
upstream application image plus `ghcr.io/teagan42/metricule`. Mount the same volume at
the path the config expects, and set `runAsUser` and `runAsGroup` to the application's
uid and gid. The wrapped images work there too, as a single container.

## Teardown

```console
$ docker compose down -v
```

`-v` deletes the Tautulli and Seerr config volumes along with Prometheus data. Omit it
to keep them.
