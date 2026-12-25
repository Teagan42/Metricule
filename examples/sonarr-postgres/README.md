# Sonarr on PostgreSQL

Reads Sonarr's library straight from its PostgreSQL database and refreshes each metric
when the underlying table changes, using Metricule-managed `LISTEN`/`NOTIFY` triggers.
A write in Sonarr reaches `/metrics` within the debounce window.

The download queue, health checks, and disk space live in Sonarr's memory, not its
database, so a second source polls Sonarr's API for them. With both, this config
exports everything [`examples/sonarr`](../sonarr/README.md) does, including Varken's
`varken_sonarr_hash`, and replaces it rather than running beside it.

Requires Sonarr v4 configured for PostgreSQL (`PostgresHost` and friends in
`config.xml`). A SQLite-backed Sonarr has no notification mechanism; use the API
example.

## Metrics

| Metric | Labels | Refreshed by writes to |
|---|---|---|
| `sonarr_series` | `status`, `monitored` | `Series` |
| `sonarr_wanted_missing_episodes` | | `Episodes`, `Series` |
| `sonarr_episode_files` | `quality` | `EpisodeFiles` |
| `sonarr_episode_file_bytes` | `quality` | `EpisodeFiles` |
| `sonarr_history_events_24h` | `event` | `History` |
| `sonarr_blocklist_items` | | `Blocklist` |
| `sonarr_pending_releases` | | `PendingReleases` |
| `varken_sonarr_hash_future` | Varken's calendar labels; see [Varken's hash](#varkens-hash) | `Episodes`, `Series` |

Every label on the library metrics comes from a fixed set — an enum mapped in SQL or a
quality title — so cardinality does not grow with the library. The per-item metrics
grow with the queue and the calendar instead, and are capped per metric.

From the API, polled on the same intervals and with the same definitions as
[`examples/sonarr`](../sonarr/README.md#varken-parity): `sonarr_queue_items`,
`sonarr_queue_items_unknown`, `sonarr_queue_errored`, `sonarr_queue_warned`,
`sonarr_wanted_cutoff_unmet_episodes`, `sonarr_queue_item_size_bytes`,
`sonarr_queue_item_remaining_bytes`, `sonarr_calendar_episode_has_file`,
`varken_sonarr_hash_queue`, `sonarr_health_issue`, `sonarr_disk_free_bytes`, and
`sonarr_disk_total_bytes`. The API example's `sonarr_wanted_missing_episodes` is left
out, because the database metric of the same name replaces it.

## Database roles

Two connections, two roles:

- **`SONARR_DATABASE_URL`** — a role with `SELECT` only, used for every SQL query.
  Metricule also runs each query in a read-only transaction. A successful query
  commits and only a failed one rolls back, so `pg_stat_database` rollback-ratio
  alerts track real failures.
- **`SONARR_ADMIN_DATABASE_URL`** — the role that owns Sonarr's tables, normally the
  user in Sonarr's `config.xml`. Only a table owner can create a trigger on it.
  Metricule uses this connection once at startup to create the `metricule` schema,
  its notify function, and one trigger per watched table, then never again.

Create the read-only role on `sonarr-main` as the Sonarr user:

```sql
CREATE ROLE metricule_reader LOGIN PASSWORD 'change-me';
GRANT CONNECT ON DATABASE "sonarr-main" TO metricule_reader;
GRANT USAGE ON SCHEMA public TO metricule_reader;
GRANT SELECT ON "Series", "Episodes", "EpisodeFiles", "QualityDefinitions",
                "History", "Blocklist", "PendingReleases" TO metricule_reader;
```

Grant only those tables. Sonarr's database also holds indexer and download-client
settings, which include credentials.

## Run

```sh
export SONARR_DATABASE_URL='postgres://metricule_reader:change-me@postgres:5432/sonarr-main?sslmode=require'
export SONARR_API_KEY="$(grep -oP '(?<=<ApiKey>)[^<]+' /config/config.xml)"
export SONARR_ADMIN_DATABASE_URL='postgres://sonarr:sonarr-password@postgres:5432/sonarr-main?sslmode=require'
metricule validate --config examples/sonarr-postgres/metricule.yaml
metricule serve --config examples/sonarr-postgres/metricule.yaml
```

The API key is in Sonarr under *Settings → General → API Key*, or in `config.xml`.
Point `sources.sonarr_api.base_url` at your instance. Scrape `:9711/metrics`:

```yaml
scrape_configs:
  - job_name: sonarr-postgres
    static_configs:
      - targets: ["metricule-sonarr:9711"]
    # Rebuilds varken_sonarr_hash; see "Varken's hash" below.
    metric_relabel_configs:
      - source_labels: [__name__]
        regex: 'varken_sonarr_hash_(queue|future)'
        target_label: __name__
        replacement: varken_sonarr_hash
      - source_labels: [__name__, varken_season, varken_episode]
        regex: 'varken_sonarr_hash;(\d+);(\d+)'
        target_label: sxe
        replacement: 'S${1}E${2}'
      - source_labels: [sxe]
        regex: 'S(\d)E(\d+)'
        target_label: sxe
        replacement: 'S0${1}E${2}'
      - source_labels: [sxe]
        regex: 'S(\d+)E(\d)'
        target_label: sxe
        replacement: 'S${1}E0${2}'
      - source_labels: [__name__, downloaded]
        regex: 'varken_sonarr_hash;true'
        target_label: downloaded
        replacement: '1'
      - source_labels: [__name__, downloaded]
        regex: 'varken_sonarr_hash;false'
        target_label: downloaded
        replacement: '0'
      - source_labels: [__name__, type]
        regex: 'varken_sonarr_hash;Queue'
        target_label: protocol_id
        replacement: '0'
      - source_labels: [__name__, protocol]
        regex: 'varken_sonarr_hash;usenet'
        target_label: protocol_id
        replacement: '1'
      - source_labels: [__name__, protocol]
        regex: 'varken_sonarr_hash;usenet'
        target_label: protocol
        replacement: USENET
      - source_labels: [__name__, protocol]
        regex: 'varken_sonarr_hash;torrent'
        target_label: protocol
        replacement: TORRENT
      - regex: 'varken_(season|episode)'
        action: labeldrop
```

Check one metric without starting the server or touching triggers:

```sh
metricule test --config examples/sonarr-postgres/metricule.yaml --metric sonarr_wanted_missing_episodes
```

Inspect or remove the managed triggers:

```sh
metricule triggers status --config examples/sonarr-postgres/metricule.yaml
metricule triggers remove --config examples/sonarr-postgres/metricule.yaml
```

## Varken's hash

`varken_sonarr_hash` has a queue half and a calendar half. Both are exported under
their own names and renamed by the first relabel rule above.

- `varken_sonarr_hash_queue` (`type="Queue"`) comes from the API exactly as in
  [`examples/sonarr`](../sonarr/README.md#varkens-hash), and the other rules finish
  its labels.
- `varken_sonarr_hash_future` (`type="Future"`) comes from `Episodes` and `Series`.
  SQL formats `sxe` as `S01E02`, `downloaded` as `1` or `0`, and `airsUTC` as
  Sonarr's API does, so it needs only the rename. Unlike the API example, it covers
  Varken's real window rather than today only: episodes airing from midnight today to
  midnight tomorrow, in the database's time zone, which is Varken's sample
  `future_days = 1`. Change the two `CURRENT_DATE` bounds to match your
  `future_days`. Like Sonarr's calendar, it counts only monitored episodes of
  monitored series.

## How refresh works

All database metrics share the channel `metricule_sonarr_changed`. Metricule creates one
statement-level trigger per watched table; each sends the table name, such as
`public.Episodes`, as the payload, so only metrics watching that table re-run.

A series refresh in Sonarr updates episodes in many separate statements.
`debounce: 2s` collapses that burst into one query.

The API metrics poll, because the API has no change feed.

Notifications are invalidation hints, not a durable log. A notification sent while
Metricule is disconnected is lost, so every metric also has a `fallback_interval`
that re-runs it regardless.

## Known limitations

**Time-driven values lag by up to `fallback_interval`.** An episode becomes missing
when its air date passes, and a history event leaves the 24-hour window as time
passes. Neither is a write, so no trigger fires. Those two metrics use a 5-minute
fallback; lower it if you need faster updates.

**`sonarr_wanted_missing_episodes` approximates Sonarr's Wanted view.** It counts
monitored episodes of monitored series with no file whose `AirDateUtc` has passed,
excluding specials (season 0). Sonarr's own query can differ slightly between
versions. Use the API example's metric of the same name if the numbers must match
the UI exactly.

**API metrics share the API example's limits.** Queue detail is capped at 200 items,
unknown-series items are excluded from per-item metrics, and
`sonarr_calendar_episode_has_file` uses Sonarr's default window. See [`examples/sonarr`](../sonarr/README.md#known-limitations).

**Two credentials.** The database roles cover the library metrics; the API metrics
also need `SONARR_API_KEY`. If the API is down, only the API metrics fail; the library
metrics keep refreshing.

**Schema coupling.** The queries depend on Sonarr's internal schema, which is not a
public API. A Sonarr migration that renames a column fails the affected metric
visibly (`metricule_collection_errors_total`); it does not produce zeros. If a
watched table is renamed away, trigger provisioning fails as a whole and logs an
error at startup. Collection continues on `fallback_interval` alone.

**Sonarr migrations and triggers.** Triggers live on Sonarr's tables. If a migration
recreates a table, its trigger is dropped with it; restart Metricule to reapply it.
`cleanup_on_shutdown` is `false` so ordinary restarts do not churn triggers.

**`QualityDefinitions` changes do not trigger a refresh.** Renaming a quality is
rare; the change appears on the next fallback run.
