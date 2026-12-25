# Radarr on PostgreSQL

Reads Radarr's library straight from its PostgreSQL database and refreshes each metric
when the underlying table changes, using Metricule-managed `LISTEN`/`NOTIFY` triggers.
A write in Radarr reaches `/metrics` within the debounce window.

The download queue, health checks, and disk space live in Radarr's memory, not its
database, so a second source polls Radarr's API for them. With both, this config
exports everything [`examples/radarr`](../radarr/README.md) does, including Varken's
`varken_radarr_hash`, and replaces it rather than running beside it.

Requires Radarr v4 or later configured for PostgreSQL (`PostgresHost` and friends in
`config.xml`). A SQLite-backed Radarr has no notification mechanism; use the API
example.

## Metrics

| Metric | Labels | Refreshed by writes to |
|---|---|---|
| `radarr_movies` | `status`, `monitored` | `Movies`, `MovieMetadata` |
| `radarr_wanted_missing_movies` | | `Movies`, `MovieMetadata` |
| `radarr_movie_files` | `quality` | `MovieFiles` |
| `radarr_movie_file_bytes` | `quality` | `MovieFiles` |
| `radarr_history_events_24h` | `event` | `History` |
| `radarr_blocklist_items` | | `Blocklist` |
| `radarr_pending_releases` | | `PendingReleases` |

Every label on the library metrics comes from a fixed set — an enum mapped in SQL or a
quality title — so cardinality does not grow with the library. The per-item API
metrics grow with the queue instead, and are capped per metric.

From the API, polled on the same intervals and with the same definitions as
[`examples/radarr`](../radarr/README.md#varken-parity): `radarr_queue_items`,
`radarr_queue_items_unknown`, `radarr_queue_errored`, `radarr_queue_warned`,
`radarr_wanted_cutoff_unmet_movies`, `radarr_queue_item_size_bytes`,
`radarr_queue_item_remaining_bytes`, `varken_radarr_hash`,
`radarr_calendar_movie_has_file`, `radarr_health_issue`, `radarr_disk_free_bytes`, and
`radarr_disk_total_bytes`. The API example's `radarr_wanted_missing_movies` is left out,
because the database metric of the same name replaces it.

## Database roles

Two connections, two roles:

- **`RADARR_DATABASE_URL`** — a role with `SELECT` only, used for every SQL query.
  Metricule also runs each query in a read-only transaction. A successful query
  commits and only a failed one rolls back, so `pg_stat_database` rollback-ratio
  alerts track real failures.
- **`RADARR_ADMIN_DATABASE_URL`** — the role that owns Radarr's tables, normally the
  user in Radarr's `config.xml`. Only a table owner can create a trigger on it.
  Metricule uses this connection once at startup to create the `metricule` schema,
  its notify function, and one trigger per watched table, then never again.

Create the read-only role on `radarr-main` as the Radarr user:

```sql
CREATE ROLE metricule_reader LOGIN PASSWORD 'change-me';
GRANT CONNECT ON DATABASE "radarr-main" TO metricule_reader;
GRANT USAGE ON SCHEMA public TO metricule_reader;
GRANT SELECT ON "Movies", "MovieMetadata", "MovieFiles", "QualityDefinitions",
                "History", "Blocklist", "PendingReleases" TO metricule_reader;
```

Grant only those tables. Radarr's database also holds indexer and download-client
settings, which include credentials.

## Run

```sh
export RADARR_DATABASE_URL='postgres://metricule_reader:change-me@postgres:5432/radarr-main?sslmode=require'
export RADARR_API_KEY="$(grep -oP '(?<=<ApiKey>)[^<]+' /config/config.xml)"
export RADARR_ADMIN_DATABASE_URL='postgres://radarr:radarr-password@postgres:5432/radarr-main?sslmode=require'
metricule validate --config examples/radarr-postgres/metricule.yaml
metricule serve --config examples/radarr-postgres/metricule.yaml
```

The API key is in Radarr under *Settings → General → API Key*, or in `config.xml`.
Point `sources.radarr_api.base_url` at your instance. Scrape `:9712/metrics`:

```yaml
scrape_configs:
  - job_name: radarr-postgres
    static_configs:
      - targets: ["metricule-radarr:9712"]
    # Finishes varken_radarr_hash's labels; see "Varken's hash" below.
    metric_relabel_configs:
      - source_labels: [__name__, name, varken_year]
        regex: 'varken_radarr_hash;(.*);(.*)'
        target_label: name
        replacement: '${1} (${2})'
      - source_labels: [__name__]
        regex: varken_radarr_hash
        target_label: protocol_id
        replacement: '0'
      - source_labels: [__name__, protocol]
        regex: 'varken_radarr_hash;usenet'
        target_label: protocol_id
        replacement: '1'
      - source_labels: [__name__, protocol]
        regex: 'varken_radarr_hash;usenet'
        target_label: protocol
        replacement: USENET
      - source_labels: [__name__, protocol]
        regex: 'varken_radarr_hash;torrent'
        target_label: protocol
        replacement: TORRENT
      - regex: varken_year
        action: labeldrop
```

Check one metric without starting the server or touching triggers:

```sh
metricule test --config examples/radarr-postgres/metricule.yaml --metric radarr_wanted_missing_movies
```

Inspect or remove the managed triggers:

```sh
metricule triggers status --config examples/radarr-postgres/metricule.yaml
metricule triggers remove --config examples/radarr-postgres/metricule.yaml
```

## Varken's hash

`varken_radarr_hash` comes from the API exactly as in the API example, so the relabel
rules above are the same. See [`examples/radarr`](../radarr/README.md#varkens-hash)
for its labels and how they differ from Varken's.

## How refresh works

All database metrics share the channel `metricule_radarr_changed`. Metricule creates one
statement-level trigger per watched table; each sends the table name, such as
`public.Movies`, as the payload, so only metrics watching that table re-run.

A library refresh in Radarr updates movies in many separate statements.
`debounce: 2s` collapses that burst into one query.

The API metrics poll, because the API has no change feed.

Notifications are invalidation hints, not a durable log. A notification sent while
Metricule is disconnected is lost, so every metric also has a `fallback_interval`
that re-runs it regardless.

## Known limitations

**`radarr_wanted_missing_movies` approximates Radarr's availability rule.** It counts
monitored movies with no file whose release status has reached their minimum
availability. Radarr's own check also weighs release dates and the availability
delay setting, so the two can differ by a few movies around a release. Use the API
example's metric of the same name if the numbers must match the UI exactly.

**History lags by up to `fallback_interval`.** An event leaves the 24-hour window as
time passes, which is not a write, so no trigger fires. That metric uses a 5-minute
fallback; lower it if you need faster updates.

**API metrics share the API example's limits.** Queue detail is capped at 200 items,
unknown-movie items are excluded from per-item metrics, and the calendar uses
Radarr's default window. See [`examples/radarr`](../radarr/README.md#known-limitations).

**Two credentials.** The database roles cover the library metrics; the API metrics
also need `RADARR_API_KEY`. If the API is down, only the API metrics fail; the library
metrics keep refreshing.

**Schema coupling.** The queries depend on Radarr's internal schema, which is not a
public API. A Radarr migration that renames a column fails the affected metric
visibly (`metricule_collection_errors_total`); it does not produce zeros. If a
watched table is renamed away, trigger provisioning fails as a whole and logs an
error at startup. Collection continues on `fallback_interval` alone.

**Radarr migrations and triggers.** Triggers live on Radarr's tables. If a migration
recreates a table, its trigger is dropped with it; restart Metricule to reapply it.
`cleanup_on_shutdown` is `false` so ordinary restarts do not churn triggers.

**`QualityDefinitions` changes do not trigger a refresh.** Renaming a quality is
rare; the change appears on the next fallback run.
