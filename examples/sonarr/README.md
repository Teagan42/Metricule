# Sonarr

Replaces [Varken](https://github.com/Boerderij/Varken)'s Sonarr collector with a
declarative Metricule configuration. No InfluxDB, and no Python service: Prometheus
scrapes Metricule, Metricule polls the Sonarr API.

## Run

```sh
export SONARR_API_KEY="$(grep -oP '(?<=<ApiKey>)[^<]+' /config/config.xml)"
metricule validate --config examples/sonarr/metricule.yaml
metricule serve --config examples/sonarr/metricule.yaml
```

The API key is in Sonarr under *Settings → General → API Key*, or in `config.xml`.
Point `base_url` at your instance and scrape `:9709/metrics`.

```yaml
scrape_configs:
  - job_name: sonarr
    static_configs:
      - targets: ["metricule-sonarr:9709"]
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

Without the rules, the two `varken_sonarr_hash_*` metrics still work under their own
names, with the raw labels listed below.

Check one metric without starting the server:

```sh
metricule test --config examples/sonarr/metricule.yaml --metric sonarr_queue_items
```

## Authentication

Sonarr accepts the API key only as an `X-Api-Key` header or an `apikey` query
parameter — it rejects `Authorization`. The config uses `type: api_key`, which keeps
the key in a secret reference:

```yaml
authentication:
  type: api_key
  header: X-Api-Key
  token:
    env: SONARR_API_KEY
```

Use `file:` instead of `env:` to read it from a mounted secret. Putting the key in the
source `headers` map would work but stores a credential in plain configuration; the
`apikey` query parameter would additionally put it in request URLs. Neither is
recommended.

`max_redirects` is 0 because a redirect would carry `X-Api-Key` to another origin.

## Varken parity

Varken wrote one InfluxDB measurement, `Sonarr`, tagged by `type`. Every field it
recorded is covered:

| Varken field | Metricule metric | Notes |
|---|---|---|
| `type=Queue` `count` | `sonarr_queue_items` | From `/queue/status`, so no pagination |
| per-item `hash` + `sonarrId`/`name`/`epname`/`sxe`/`protocol`/`quality` tags | `varken_sonarr_hash_queue` | Exported as `varken_sonarr_hash{type="Queue"}`; see below |
| `type=Missing` `count`, `episode_count` | `sonarr_wanted_missing_episodes` | Server-side total, not a date window — see below |
| `type=Missing` `show_count`, `season_count` | not replicated | See below |
| per-episode calendar `hash` + `downloaded` tag | `varken_sonarr_hash_future` | Exported as `varken_sonarr_hash{type="Future"}`; see below |

Beyond Varken, this config also exposes `sonarr_queue_item_size_bytes`,
`sonarr_queue_item_remaining_bytes`, `sonarr_calendar_episode_has_file`,
`sonarr_queue_items_unknown`,
`sonarr_queue_errored`, `sonarr_queue_warned`, `sonarr_wanted_cutoff_unmet_episodes`,
`sonarr_health_issue`, `sonarr_disk_free_bytes`, and `sonarr_disk_total_bytes`.

### Varken's hash

Varken's `hash` field existed so InfluxDB would store one row per item.
[ajanis/varken](https://github.com/ajanis/varken)'s Prometheus endpoint exported it as
`varken_sonarr_hash`: one series per queued episode (`type="Queue"`) and per calendar
episode (`type="Future"`), value 1, because its client coerces a non-numeric field to
1. This config exports the same series with a
[constant value](../../docs/configuration.md#constant-values). For new dashboards,
prefer `sonarr_queue_item_size_bytes` and `sonarr_calendar_episode_has_file`, whose
values are real data.

The two types come from different endpoints, and a Metricule metric makes one request,
so they are `varken_sonarr_hash_queue` and `varken_sonarr_hash_future`. The first rule
in [Run](#run) renames both to `varken_sonarr_hash`. The `type` label keeps them apart,
as it did in Varken.

| Label | Varken | Metricule | After the relabel rules |
|---|---|---|---|
| `sxe` | `S01E02` | absent | `S01E02` |
| `varken_season`, `varken_episode` | absent | season and episode numbers | dropped |
| `downloaded` (Future) | `1`, `0` | `true`, `false` | `1`, `0` |
| `protocol` (Queue) | `USENET`, `TORRENT` | `usenet`, `torrent` | `USENET`, `TORRENT` |
| `protocol_id` (Queue) | `1` for usenet, else `0` | absent | `1` or `0` |
| `sonarrId`, `name`, `epname` | | same | same |
| `quality` (Queue), `airsUTC` (Future) | | same | same |
| `server`, `type` | `1`, `Queue` or `Future` | same | same |

JSONPath extracts values and cannot join, pad, case, or map them, so the rules finish
the labels at scrape time.

Three behaviours differ:

- Varken fixed one label set for the metric from whichever type it wrote first, so the
  other type's own labels were empty. Here each type carries all of its labels.
- Varken set an item that left the queue or calendar to 0 and kept the series, and each
  type's write zeroed the other type's series. Metricule drops an item on the next
  collection, so `count` and `sum` agree.
- Varken's calendar covered `future_days` from today. This one covers today only; see
  below.

## Known limitations

**No relative date windows.** Varken queried `/calendar` with
`start=<today - N days>&end=<today>`. Metricule's `request.params` are static strings
with no templating, so that window is not expressible. Two consequences:

- `sonarr_wanted_missing_episodes` counts *all* monitored missing episodes from
  `/wanted/missing`, not those that aired in the last N days. For alerting this is
  usually the better signal, but it is not the same number Varken reported.
- `sonarr_calendar_episode_has_file` and `varken_sonarr_hash_future` use Sonarr's
  default calendar window, which is today only.

**No `show_count` or `season_count`.** Varken derived these by grouping missing
episodes client-side. Metricule maps rows to series and does not aggregate, and
Sonarr exposes no endpoint that returns those counts. Grouping is a query-time
concern:

```promql
count(count by (series) (sonarr_queue_item_size_bytes))
```

**Queue detail is capped.** `pageSize` is 200 and `max_series_per_metric` is 200 per
per-item metric. A deeper queue is truncated; the totals from `/queue/status` stay
correct because they are read separately. Metricule issues one request per
collection and does not paginate.

**Unknown-series items are excluded from per-item metrics.**
`includeUnknownSeriesItems` is `false` because a label selector must resolve on every
row: an item with `"series": null` would fail the whole collection, since `null: omit`
governs the value and not labels. `sonarr_queue_items_unknown` counts them instead.

**Label cardinality follows the queue.** `release` and `series` are unbounded in
principle. If your queue is large, drop the two `sonarr_queue_item_*` metrics and
alert on the totals.
