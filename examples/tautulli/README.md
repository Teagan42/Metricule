# Tautulli

Reproduces the Tautulli metrics that [ajanis/varken](https://github.com/ajanis/varken)
exposes on its Prometheus endpoint, by reading Tautulli's own SQLite database instead of
its API. Metricule runs inside Tautulli's container, with no API key, no InfluxDB, and no
Python service.

Metric names and label names are Varken's, so existing Grafana dashboards keep working.
The one exception is `varken_tautulli_stream_count`, which is renamed at export and
restored by a Prometheus relabel rule (see [Names](#names)).

## Run

[`Dockerfile`](Dockerfile) builds `tautulli/tautulli` with Metricule and this config
inside. Use it in place of the upstream image, with the same volume and environment:

```sh
docker build -f examples/tautulli/Dockerfile -t tautulli-metricule examples
docker run -d -v /srv/tautulli:/config -p 8181:8181 -p 9713:9713 tautulli-metricule
```

Metricule reads `tautulli.db` through Tautulli's own mount, so a volume only one node may
attach, such as an RBD image, is never mapped twice. It starts once the database exists,
runs as the database's owner (so `PUID` and `PGID` apply), and is restarted if it exits.
Then scrape `:9713/metrics`. Releases publish this image as
`ghcr.io/teagan42/tautulli-metricule`, tagged `<tautulli>-metricule<version>`.
[`examples/compose/seerr-tautulli`](../compose/seerr-tautulli/README.md) runs it with
Prometheus and explains the wrapper.

To run Metricule on its own, on the same host as the database:

```sh
metricule validate --config examples/tautulli/metricule.yaml
metricule serve --config examples/tautulli/metricule.yaml
```

The config expects the database at `/config/tautulli.db`, which is where the Tautulli
image keeps it. Change `sources.tautulli.path` for a bare-metal install, and run as the
uid that owns the file.

Check one metric without starting the server:

```sh
metricule test --config examples/tautulli/metricule.yaml --metric varken_tautulli_hash
```

## How it reads Tautulli

| Varken call | Tautulli API source | Table this config reads |
|---|---|---|
| `get_activity` | Live Plex session list | `sessions`: Tautulli's mirror of live streams, one row per stream, deleted when the stream stops |
| `get_libraries` | Live Plex library counts | `library_sections`: the counts Tautulli's library refresh stored |

The stream metrics use `collect.mode: auto`. SQLite's `data_version` changes on every
Tautulli commit, so they refresh within seconds of a play, pause, or stop, which is
sooner than Varken's 30-second poll. Reconciliation still runs every minute. Library
counts poll every 10 minutes, because they change only when Tautulli refreshes libraries.

## Varken parity

| Varken metric | Metricule | Notes |
|---|---|---|
| `varken_tautulli_stream_count` | `varken_tautulli_streams` | Renamed; see [Names](#names) |
| `varken_tautulli_total_bandwidth` | same | kbps reserved by Plex |
| `varken_tautulli_wan_bandwidth` | same | Every non-`lan` location counts as WAN, as in Tautulli |
| `varken_tautulli_lan_bandwidth` | same | |
| `varken_tautulli_transcode_streams` | same | |
| `varken_tautulli_direct_streams` | same | |
| `varken_tautulli_direct_play_streams` | same | |
| `varken_tautulli_hash` (`type="Session"`) | same | One series per stream, value 1; labels below |
| `varken_tautulli_total` | same | Excludes deleted sections |
| `varken_tautulli_seasons`, `_episodes` | same | Show libraries only, as in Varken |
| `varken_tautulli_artists`, `_albums`, `_tracks` | same | Music libraries only, as in Varken |

Varken's `server` label is the number of its `[tautulli-N]` section. This config sets
`server="1"`; change the `static_labels` if your dashboards filter on another value.

### Session labels

`varken_tautulli_hash` carries Varken's session labels, with the same transformations.
`copy` becomes `Direct Stream`, an empty video decision becomes `Music`, quality is
derived from the stream resolution or container, `osx` and `windows` become `macOS` and
`Windows`, and player state is `0` for playing, `1` for paused, and `3` for buffering.

These labels are present: `audio_codec`, `device_type`, `friendly_name`, `ip_address`,
`media_type`, `platform`, `player_state`, `product`, `progress_percent`, `quality`,
`quality_profile`, `relayed`, `secure`, `server`, `session_id`, `stream_audio_codec`,
`title`, `transcode_decision`, `transcode_hw_decoding`, `transcode_hw_encoding`, `type`,
`username`, and `video_decision`.

These labels are absent, because Tautulli does not store them:

| Label | Why |
|---|---|
| `latitude`, `longitude`, `location`, `full_location`, `region_code` | Varken resolved each public IP through Tautulli's `get_geoip_lookup`, which asks plex.tv. Neither the public IP nor the result is in the database. |
| `product_version` | Not a column in `sessions` |
| `audio_profile` | Not a column in `sessions` |

Geomap panels that rely on `latitude` and `longitude` therefore have no data. The
remaining labels are enough for stream tables, per-user, per-platform, and transcode
panels.

## Names

Metricule reserves the `_count` suffix for histogram families, so it refuses
`varken_tautulli_stream_count`. The config exports `varken_tautulli_streams`, and this
Prometheus rule restores the original name:

```yaml
scrape_configs:
  - job_name: tautulli
    static_configs:
      - targets: ["metricule-tautulli:9713"]
    metric_relabel_configs:
      - source_labels: [__name__]
        regex: varken_tautulli_streams
        target_label: __name__
        replacement: varken_tautulli_stream_count
```

## Known limitations

**Activity lags Plex by Tautulli's processing.** The `sessions` table is written by
Tautulli's activity handler as Plex reports state changes. Varken asked Tautulli, which
asked Plex. Counts agree once Tautulli has processed an event, normally within seconds.

**Library counts move on Tautulli's schedule.** `library_sections` holds what Tautulli's
last library refresh fetched from Plex (every 12 hours by default). Varken fetched live
counts hourly. Refresh libraries in Tautulli, or shorten its interval, for fresher numbers.

**Ended sessions disappear.** Varken's exporter held an ended session's series at `0`
until restart. Metricule removes the series, so `sum(varken_tautulli_hash)` and
`count(varken_tautulli_hash)` both equal the stream count.

**`progress_percent` churns series.** It changes as playback advances, so each stream
produces a new series for each percent played, exactly as Varken did. Remove the label
from `mapping.labels` if your dashboards do not use it.

**Label formatting.** Values come from Tautulli's database rather than its API, so
fields Tautulli stores as integers appear as `0` or `1`, and an unset field is an empty
string. Title casing applies to the first letter of single-word values, which covers
every value Plex reports for these fields.

**No history import.** Varken's `get_historical` backfilled InfluxDB once. Prometheus
cannot ingest past samples through a scrape, so there is no equivalent.

**One Plex server.** Tautulli monitors one server. Run Metricule in each Tautulli
instance and give each its own `server` label.
