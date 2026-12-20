# Seerr

Reproduces the Overseerr metrics that [ajanis/varken](https://github.com/ajanis/varken)
exposes on its Prometheus endpoint, by reading [Seerr](https://github.com/seerr-team/seerr)'s
SQLite database instead of its API. Seerr is the merged Overseerr and Jellyseerr project
and keeps Overseerr's schema, so the same queries work against an Overseerr or Jellyseerr
database.

Metric names and label names are Varken's, so existing Grafana dashboards keep working,
with two exceptions: `varken_overseerr_count` is renamed at export (see [Names](#names)),
and per-request series carry `tmdb_id` instead of `title`.

## Run

```sh
metricule validate --config examples/seerr/metricule.yaml
metricule serve --config examples/seerr/metricule.yaml
```

The config expects the database at `/app/config/db/db.sqlite3`, which is
`$CONFIG_DIRECTORY/db/db.sqlite3` in the Seerr image. Seerr writes it as the `node` user,
uid 1000, so run the sidecar as that uid. Scrape `:9714/metrics`.

[`examples/compose/seerr-tautulli`](../compose/seerr-tautulli/README.md) runs Seerr, this
sidecar, and Prometheus together.

A Seerr instance configured for PostgreSQL (`DB_TYPE=postgres`) needs a `postgres` source
instead. The queries are standard SQL apart from `strftime` in `varken_overseerr_hash`.

## Varken parity

Varken ran two collectors: request totals from `GET /api/v1/request/count`, and the
latest requests from `GET /api/v1/request?filter=all&sort=added`. Each query here
reproduces the server-side logic of those endpoints.

| Varken metric | Metricule | Notes |
|---|---|---|
| `varken_overseerr_total` | same | Requests with their media |
| `varken_overseerr_movies` | same | |
| `varken_overseerr_tv` | same | |
| `varken_overseerr_pending` | same | Request status 1 |
| `varken_overseerr_approved` | same | Request status 2 |
| `varken_overseerr_declined` | same | Request status 3 |
| `varken_overseerr_processing` | same | Approved, media not yet available; 4K requests judged by 4K status |
| `varken_overseerr_available` | same | Approved, media available; 4K requests judged by 4K status |
| `varken_overseerr_count` | `varken_overseerr_latest_requests` | Renamed; see [Names](#names) |
| `varken_overseerr_hash` (`type="Requests"`) | same | One series per recently requested media item; labels below |

The request-count metrics carry only `type="Request_Counts"`, as Varken's did. The
latest-request metrics also carry `server="1"`, Varken's `[overseerr-N]` section number.

### Latest requests

Varken fetched `num_latest_requests_to_fetch` requests, 10 by default. Both latest-request
queries end in `LIMIT 10`; change both if you used another value. `filter=all` excludes
requests whose media is blocklisted, and so do the queries.

For each request, Varken then looked up the media and labelled the point with:

| Label | Source |
|---|---|
| `request_type` | `1` for a movie, `0` for TV |
| `status` | The media's status: 1 unknown, 2 pending, 3 processing, 4 partially available, 5 available, 7 deleted |
| `requested_user` | Display name of the media's first requester, using Seerr's order: username, Plex username, Jellyfin username, email |
| `requested_date` | That first request's creation time, ISO 8601 in UTC |
| `tmdb_id` | Replaces Varken's `title`; see below |

Two recent requests for the same media item yield identical labels, so Varken stored one
series for them. The query returns one row per media item, which matches.

## Names

Metricule reserves the `_count` suffix for histogram families, so it refuses
`varken_overseerr_count`. The config exports `varken_overseerr_latest_requests`, and this
Prometheus rule restores the original name:

```yaml
scrape_configs:
  - job_name: seerr
    static_configs:
      - targets: ["metricule-seerr:9714"]
    metric_relabel_configs:
      - source_labels: [__name__]
        regex: varken_overseerr_latest_requests
        target_label: __name__
        replacement: varken_overseerr_count
```

## Known limitations

**No `title` label.** Varken took titles from `/api/v1/movie/{id}` and `/api/v1/tv/{id}`,
which Seerr fetches from TMDB on demand. Seerr's database stores the TMDB id and no title,
so `varken_overseerr_hash` carries `tmdb_id` instead. Dashboards that display `title` need
a value mapping or a link to `https://www.themoviedb.org/movie/<tmdb_id>`.

**`completed` is not exported.** Seerr's `/request/count` added a `completed` count that
Varken never recorded, so this config leaves it out too. Add a metric with
`r.status = 5` if you want it.

**`requested_user` can be an email address.** Seerr falls back to the email for users
with no username. Varken exported it the same way. Drop the label if Prometheus must not
hold email addresses.

**Ended requests disappear.** Varken's exporter held a request's series at `0` once it
left the latest-N window. Metricule removes the series.

**Every commit refreshes.** SQLite reports database-wide change only, and Seerr commits
for session and settings updates as well as requests. Each refresh runs ten indexed
counts, so the cost is small; switch `collect.mode` to `poll` if it is not.
