# Configuration reference

Metricule is configured by YAML documents, in one file or
[split across several](#splitting-configuration-across-files). The format is a versioned public
interface: **unknown keys are rejected**, not ignored, so a typo fails validation
instead of silently disabling a metric.

Validate a file before deploying it:

```sh
metricule validate --config /etc/metricule/config.yaml
```

`validate` is offline. It reads neither the environment nor the referenced secret
files, so it runs in CI without production credentials. Add `--online` to additionally
open each source. Add `--print-config` to print the effective configuration after
defaults are applied, with every secret reference redacted.

The machine-readable schema ships with the binary:

```sh
metricule config schema > v1alpha1.schema.json
```

Point your editor at it for completion and structural checking. The schema is
deliberately a **subset** of what `metricule validate` enforces: cross-field rules such
as "this metric's `source` must name a declared source" are beyond JSON Schema's reach.
See [ADR 0007](adr/0007-schema-validation-parity.md).

> **Status.** `metricule validate`, `metricule serve`, `metricule test`,
> `metricule config schema`, and `metricule version` work today. Polling, mapping,
> snapshot publication, exposition, PostgreSQL `LISTEN/NOTIFY`, SQLite
> `data_version` observation, and opt-in managed triggers are implemented.

## Document structure

```yaml
apiVersion: metricule.io/v1alpha1   # required
kind: Exporter                      # required
metadata: {}                        # optional, informational
server: {}                          # optional, defaulted
defaults: {}                        # optional, defaulted
sources: {}                         # required, at least one across all files
metrics: []                         # required, at least one across all files
```

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `apiVersion` | string | yes | — | Must be `metricule.io/v1alpha1`. Any other value is refused. |
| `kind` | string | yes | — | Must be `Exporter`. |
| `metadata` | object | no | `{}` | Informational only; never affects collection or exposition. |
| `server` | object | no | see below | Exposition endpoints. |
| `defaults` | object | no | see below | Inherited collection settings and resource bounds. |
| `sources` | map | yes | — | Named data sources. At least one. |
| `metrics` | list | yes | — | Output metric families. At least one. |

A file may contain exactly one YAML document. A second document would be silently
ignored, hiding half the configuration, so it is refused.

## Splitting configuration across files

`--config` accepts a file or a directory, and may be repeated. Every command that
takes `--config` (`serve`, `validate`, `test`, `triggers`) accepts the same forms:

```sh
metricule serve --config /etc/metricule/conf.d
metricule serve --config base.yaml --config services/
```

The resolved files merge into one configuration, which is then defaulted and
validated as a whole:

| Rule | Detail |
|---|---|
| Directory contents | Top-level `*.yaml` and `*.yml` files, in name order. Subdirectories, other extensions, and hidden entries (names starting with `.`) are ignored, so a Kubernetes ConfigMap mount loads correctly. A directory with no matching file is an error. |
| Load order | Arguments in the order given; within a directory, by file name. Order only affects the order of `metrics`. |
| Header | Every file must declare `apiVersion` and `kind`. A stray YAML file therefore fails loudly instead of being merged. |
| `sources` | Merged by name. The same source name in two files is an error naming both files. |
| `metrics` | Concatenated. A metric name used in two files is rejected, as it is within one file. |
| `metadata`, `server`, `defaults` | Each may appear in at most one file, and applies to every file. Declaring one in two files is an error rather than a field-by-field merge. |
| Duplicated paths | Naming the same file twice, directly or through a directory, is an error. |

A typical layout keeps shared settings in one file and one file per service:

```text
conf.d/
  00-base.yaml     # apiVersion, kind, server, defaults
  sonarr.yaml      # apiVersion, kind, the sonarr source and its metrics
  radarr.yaml      # apiVersion, kind, the radarr source and its metrics
```

Diagnostics name the file and the index within it:

```text
error: conf.d/radarr.yaml: metrics[0].name: duplicate metric name "queue_items", already declared by conf.d/sonarr.yaml: metrics[0]
```

A metric may reference a source declared in another file. `--print-config` prints the
merged document. The JSON Schema describes a single file, so it requires only
`apiVersion` and `kind`; "at least one source and one metric" is checked across the
merged set by `metricule validate`. See [ADR 0013](adr/0013-multi-file-configuration.md).

### `metadata`

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `name` | string | no | `""` | Deployment name. |
| `description` | string | no | `""` | Free text. |

### `server`

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `listen` | string | no | `0.0.0.0:9108` | Listen address for the HTTP server. |
| `metrics_path` | string | no | `/metrics` | Prometheus exposition path. |
| `health_path` | string | no | `/healthz` | Liveness path. |
| `readiness_path` | string | no | `/readyz` | Readiness path. |

Every path must begin with `/`, and no two may be equal.

## Defaults

`defaults` supplies values that metrics inherit when they omit the equivalent field.
Inheritance is per field, not per block: a metric that sets only `collect.interval`
still inherits `collect.timeout`.

### `defaults.collection`

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `interval` | duration | no | `30s` | Poll period inherited by `collect.interval`. |
| `timeout` | duration | no | `10s` | Per-collection timeout inherited by `collect.timeout`. Also the default PostgreSQL `query_timeout`. |
| `reconcile_interval` | duration | no | `5m` | Reconciliation period inherited by `collect.fallback_interval` in `notify` and `auto` modes. |
| `debounce` | duration | no | `250ms` | Change-notification debounce inherited by `collect.debounce`. |
| `jitter` | duration | no | `0s` | Random schedule offset inherited by `collect.jitter`. Zero means every schedule fires on its exact tick. |

Durations are Go duration strings: `250ms`, `30s`, `5m`, `1h30m`. They must be quoted
strings, not bare numbers — `interval: 30` is refused, because a bare integer would
silently mean nanoseconds.

### `defaults.limits`

Bounds on resource consumption (P5, §8.7). Each must be greater than zero, and
`max_series_per_metric` must not exceed `max_total_series` — otherwise one metric could
consume the entire global budget.

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `max_series_per_metric` | integer | no | `1000` | Maximum distinct labelsets one metric family may publish. |
| `max_rows_per_query` | integer | no | `10000` | Maximum rows read from one query or JSON array. |
| `max_concurrent_collections` | integer | no | `4` | Maximum collections running at once. |
| `max_total_series` | integer | no | `100000` | Global cap on published series. |
| `max_metrics` | integer | no | `1000` | Maximum configured metric families. Checked against the length of `metrics` at validation time. |
| `max_label_value_bytes` | integer | no | `1024` | Maximum length of a single label value. |

On overflow the affected collection fails atomically and its previous snapshot is kept
or dropped per the failure policy. Results are never silently truncated.

### `defaults.failure`

Staleness policy for a collection that fails (§8.4). Neither mode ever substitutes zero
for an unavailable value (P3, AD-010).

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `mode` | enum | no | `retain` | `retain` keeps the last successful samples until `max_stale_age` elapses, then omits them. `drop` omits the affected samples immediately. |
| `max_stale_age` | duration | no | `5m` | Retention bound for `retain`. Ignored by `drop`. |

Choose `drop` when a stale reading is more misleading than an absent one — a queue depth
or a file size, for example. Choose `retain` when brief source unavailability should not
create gaps in a slow-moving series.

## Secret references

Credential-bearing fields are never plain strings. They are reference objects with
**exactly one** of three keys (§5.3):

```yaml
dsn:
  env: APP_DATABASE_URL          # read from the environment
dsn:
  file: /run/secrets/app_db_url  # read from a file; a trailing newline is stripped
dsn:
  value: postgres://localhost/x  # literal, development only
```

Setting none is an error ("secret reference is empty"); setting more than one is an
error ("secret reference is ambiguous").

Resolution happens at startup, not during validation. `metricule validate` checks the
*shape* of a reference, so a missing environment variable or an unreadable file surfaces
when `metricule serve` starts, not in CI.

Resolved values never appear in logs, validation diagnostics, HTTP responses, error
messages, or `--print-config` output. `--print-config` renders a reference as
`env:APP_DATABASE_URL` or `file:/run/secrets/app_db_url`; a literal becomes
`literal:[REDACTED]`. That output is for reading, not for reloading: the reference form
is a scalar where the loader expects a mapping, so a dump is deliberately not a valid
input document.

There is no general `${VARIABLE}` expansion. Reference objects are the only indirection,
which keeps the set of values that can come from outside the file explicit and
auditable.

## Sources

`sources` is a map from name to source definition. The name identifies the source in
metric definitions and appears as a label value in Metricule's own telemetry, so it must
match `^[a-zA-Z_][a-zA-Z0-9_]*$` — `app_db` is valid, `app-db` is not.

`type` is the discriminator and is required. The remaining keys are validated against
the declared type, so a `sqlite` source rejects a `pool` block rather than ignoring it.

| `type` | Adapter | `poll` | `notify` | `auto` | Trigger management |
|---|---|---|---|---|---|
| `postgres` | PostgreSQL | yes | yes (`LISTEN`/`NOTIFY`) | yes | yes, opt-in |
| `sqlite` | SQLite | yes | no | yes (`PRAGMA data_version`) | no |
| `http` | HTTP/JSON | yes | no | yes (falls back to polling) | no |
| `mysql` | MySQL | yes | no | yes (falls back to polling) | no |

`notify` on a source type that does not advertise notifications is refused at
validation time, before any connection is opened.

### `type: postgres`

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `dsn` | secret ref | yes | — | Connection string. Use a role with `SELECT` only (§14.2). |
| `pool.max_open` | integer | no | `4` | Maximum open connections. Must be positive. |
| `pool.max_idle` | integer | no | `2` | Maximum idle connections. Must not be negative, and must not exceed `max_open`. |
| `query_timeout` | duration | no | `defaults.collection.timeout` | Statement timeout for collection queries. |
| `tls.mode` | enum | no | libpq default | One of `disable`, `allow`, `prefer`, `require`, `verify-ca`, `verify-full`. Maps to libpq `sslmode`. |
| `tls.root_cert` | string | no | `""` | CA certificate path. |
| `tls.cert` | string | no | `""` | Client certificate path. |
| `tls.key` | string | no | `""` | Client key path. |
| `triggers` | object | no | absent — disabled | Opt-in managed notification triggers (AD-006). |
| `triggers.manage` | boolean | yes within `triggers` | — | `true` provisions triggers. Nothing is created unless this is set. |
| `triggers.schema` | string | no | `metricule` | Schema that holds the generated objects. Must be a plain identifier. |
| `triggers.cleanup_on_shutdown` | boolean | no | `false` | Removes the managed objects on exit. Off by default to avoid trigger churn across restarts. |
| `triggers.dsn` | secret ref | no | falls back to `dsn` | Separate provisioning credentials. Omitting it warns, because the collection role should not hold schema-owner privileges. |

`serve` applies managed triggers at startup when `manage: true`; `metricule triggers
plan|apply|status|remove` provisions, inspects, or removes them explicitly. See
[`triggers.md`](triggers.md) for ownership markers, privileges, and failure behavior.

### `type: mysql`

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `dsn` | secret ref | yes | — | MySQL DSN, for example `user:pass@tcp(db:3306)/app`. TLS and timeouts belong in the DSN. A DSN enabling `multiStatements` is rejected. |
| `pool.max_open` | integer | no | `4` | Maximum open connections. Must be positive. |
| `pool.max_idle` | integer | no | `2` | Maximum idle connections. Must not exceed `max_open`. |
| `query_timeout` | duration | no | `defaults.collection.timeout` | Statement timeout for collection queries. |

Every collection runs inside `START TRANSACTION READ ONLY`, so the server rejects
writes even if a query is misconfigured. Grant the collection user `SELECT` only and
keep `multiStatements` off; the adapter refuses a DSN that enables it. MySQL has no
adapter-level TLS block — use the driver's `tls` DSN parameter.

MySQL advertises querying and polling only. `notify` is rejected; `auto` resolves to
polling.

### `type: sqlite`

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `path` | string | yes | — | Path to the database file. |
| `readonly` | boolean | no | `true`, always | SQLite collection is read-only in v0.1 (AD-007). The value is forced to `true`. |
| `busy_timeout` | duration | no | `3s` | How long to wait on a locked database. Must be positive. |
| `change_check_interval` | duration | no | `2s` | How often the observer connection reads `PRAGMA data_version`. Must be positive. |

Mount the file read-only. A WAL database also needs its `-wal` and `-shm` siblings
readable, and the containing directory must be readable by the exporter's UID.

`data_version` only reports database-wide change, so any commit invalidates every plan
that depends on the source (§7.4).

### `type: http`

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `base_url` | string | yes | — | Scheme must be `http` or `https`, and a host is required. |
| `timeout` | duration | no | `5s` | Request timeout. Must be positive. |
| `headers` | map | no | `{}` | Static headers sent on every request. |
| `authentication` | object | no | none | See below. |
| `allowed_paths` | list | no | `[]` — any path | Request allow-list. When non-empty, a metric may only request a listed path, exactly. Each entry must begin with `/`. |
| `max_response_bytes` | integer | no | `4194304` (4 MiB) | Response body read limit (§11.3). Must be positive. |
| `max_redirects` | integer | no | `0` | Redirect budget. Zero follows none. Cross-origin redirects are refused regardless of this value, because a redirect can carry a credentialed request to another origin. |
| `retries` | integer | no | `2` | Retry attempts per collection. Must not be negative. |

Set `allowed_paths` whenever the configuration is not fully trusted. Without it, any
path under `base_url` is reachable, which turns the exporter into a general outbound
fetcher driven by its own config file.

#### `authentication`

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `type` | enum | yes | — | `bearer`, `basic`, or `api_key`. |
| `token` | secret ref | for `bearer`, `api_key` | — | Sent as `Authorization: Bearer`, or in `header`. Rejected for `basic`. |
| `username` | string | for `basic` | — | Rejected for `bearer` and `api_key`. |
| `password` | secret ref | for `basic` | — | Rejected for `bearer` and `api_key`. |
| `header` | string | for `api_key` | — | Header carrying `token`. Rejected for `bearer` and `basic`. |

Only GET is supported in v0.1, so there is no request body to sign and no OAuth2 refresh
flow.

`api_key` exists for APIs that reject `Authorization` and require a named header.
Sonarr and Radarr are the common case:

```yaml
authentication:
  type: api_key
  header: X-Api-Key
  token:
    env: SONARR_API_KEY
```

`header` must be a valid HTTP field name and must not be `Authorization`; use `bearer`
or `basic` for that. The resolved credential is applied after static headers, so a
`headers` entry of the same name cannot shadow it.

A key can also be passed as a query parameter through `request.params`, but that puts
it in request URLs, and `params` holds plain strings rather than secret references.
Prefer `api_key`.

## Metrics

`metrics` is a list. Each entry declares one output family and how to collect it.

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `name` | string | yes | — | Prometheus metric name. See naming rules below. |
| `help` | string | yes | — | Family help text. Must not be empty. |
| `type` | enum | yes | — | `gauge`, `counter`, `state_set`, or `histogram`. |
| `source` | string | yes | — | Name of a declared source. |
| `query` | object | for SQL sources | — | SQL definition. Rejected for `http` sources. |
| `request` | object | for `http` sources | — | HTTP request definition. Rejected for SQL sources. |
| `lookups` | list | no | `[]` | Per-row enrichment from an `http` source. See [`lookups`](#lookups). |
| `mapping` | object | yes | — | How a result becomes samples. |
| `collect` | object | no | `mode: poll` with inherited timings | Scheduling. |
| `limits` | object | no | inherits `defaults.limits` | Per-metric bounds, inherited field by field. |
| `failure` | object | no | inherits `defaults.failure` | Per-metric staleness policy. |

### Metric types

- **`gauge`** — a point-in-time value that may rise and fall.
- **`counter`** — requires a *persisted monotonic cumulative* source value (§8.5). A
  `SELECT COUNT(*)` of current rows is a gauge even when its name ends in `_total`,
  because deleting rows would make it fall. Reading a ledger's running sum is a counter.
  Counter names that do not end in `_total` produce a warning, not an error.
- **`state_set`** — emits one gauge series per configured state, carrying a generated
  `state` label: `1` for the matching state and `0` for the rest. A Metricule mapping
  abstraction, not a separate Prometheus wire type. `mapping.states` is required, and
  bounds state cardinality by configuration so source data cannot grow it.
- **`histogram`** — exposes cumulative buckets already persisted by the application.
  `mapping.buckets`, `mapping.count`, and `mapping.sum` are required. The result must
  contain a `+Inf` bucket whose value equals `count`, and bucket counts must be
  non-decreasing as the bound grows. Metricule never cumulates or derives bucket
  arithmetic; a non-cumulative result is an error, not a silent rewrite. Summaries are
  not supported.

#### Histogram example

```yaml
- name: app_request_duration_seconds
  help: Request duration from persisted buckets
  type: histogram
  source: appdb
  query:
    sql: |
      SELECT route, le, bucket_count AS value,
             total_count AS count, total_sum AS sum
      FROM request_latency_buckets
  mapping:
    value: value
    buckets: le
    count: count
    sum: sum
    labels:
      route: route
```

`le` may be a number, a numeric string, or `+Inf`. `count` and `sum` must be constant
for every row sharing a labelset. `mapping.scale` multiplies bucket bounds and the sum,
never the counts, which is what unit conversion means for a histogram (for example
seconds to milliseconds). A `null` in any histogram field follows `mapping.null` for
the whole series: `omit` drops that histogram, `fail` fails the collection.

### Naming rules

- `name` must match `^[a-zA-Z_:][a-zA-Z0-9_:]*$`.
- The `metricule_` prefix is reserved for Metricule's own telemetry.
- The `_bucket`, `_sum`, and `_count` suffixes are reserved because Metricule generates
  them for histogram families. Do not name a metric with one of them.
- Label names must match `^[a-zA-Z_][a-zA-Z0-9_]*$`, and the `__` prefix is reserved by
  Prometheus.
- Two metrics may not share a name.
- Names that are not lowercase produce a warning. Prefer lowercase `snake_case`, a
  namespace prefix, base units (`_seconds`, `_bytes`), and variable dimensions in labels
  rather than in names (§8.6).

### `query` (SQL sources)

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `sql` | string | yes | — | The statement to execute. Must not be blank. |

Write one aggregate query per metric and let the database do the aggregation. SQL syntax
and result shape are not checked offline — that needs a live connection, which is what
`metricule validate --online` is for.

### `request` (HTTP sources)

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `method` | string | no | `GET` | Only `GET` is supported in v0.1. |
| `path` | string | yes | — | Must begin with `/`, and must appear in the source's `allowed_paths` when that list is non-empty. |
| `params` | map | no | `{}` | Query-string parameters. |
| `headers` | map | no | `{}` | Per-request headers, in addition to the source's. |

### `lookups`

A lookup adds fields to every row of a result by calling an `http` source once per
distinct key, with request parameters taken from that row. `mapping.labels` then reads
each field by its name. Use it when a source holds a key but not what it resolves to,
such as an IP address whose location only an API knows.

```yaml
lookups:
  - source: tautulli_api
    request:
      path: /api/v2
      params:
        cmd: get_geoip_lookup
    params_from:
      ip_address: ip_address       # request parameter: result column
    fields:
      latitude: "$.response.data.latitude"
      longitude: "$.response.data.longitude"
    optional: true
mapping:
  labels:
    latitude: latitude
    longitude: longitude
```

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `source` | string | yes | — | An `http` source. Its authentication, `allowed_paths`, response limit, and retries apply. |
| `request` | object | yes | — | Same fields as [`request`](#request-http-sources). `params` holds the static parameters. |
| `params_from` | map | yes | — | Request parameter to the field supplying its value: a column name for SQL metrics, an RFC 9535 JSONPath relative to the row for `http` metrics. The selector need not appear in `mapping`. A parameter may not also appear in `request.params`. |
| `fields` | map | yes | — | Output field to an RFC 9535 JSONPath evaluated against the response. Names follow label-name rules and must be unique across a metric's lookups. |
| `cache_ttl` | duration | no | `1h` | How long a response is reused for the same parameters. |
| `max_cache_entries` | integer | no | `1000` | Cache bound. When full, expired entries go first, then the soonest to expire. |
| `timeout` | duration | no | `2s` | Budget for all of one collection's lookups together. Must be shorter than `collect.timeout`. |
| `optional` | boolean | no | `false` | When the source cannot be built at startup, typically because its credential is unset, disable the lookup with a warning instead of failing. |

In `mapping.labels`, a value that names a lookup field reads that field, on every source
type. Field names are plain identifiers and selectors begin with `$`, so the two cannot
be confused. On an `http` metric, the lookup source may be the metric's own source.

```yaml
# http metric: key on a selector, read the field by name
lookups:
  - source: api
    request: { path: /geo }
    params_from:
      ip: "$.ip"
    fields:
      city: "$.city"
mapping:
  rows: "$.clients[*]"
  value: "$.bytes"
  labels:
    client: "$.name"
    city: city
```

Lookups run during collection, after the query and before mapping, so a scrape never
waits on one. They degrade rather than fail:

- A row whose key is empty or null makes no request, and neither does an `http` row
  whose key selector matches nothing.
- A field that matches nothing or matches null is set to an empty string, so a label
  built from it is empty and dropped by Prometheus. Nothing is invented (P3).
- The first failed request in a collection stops further requests until the next
  collection, and so does an exhausted `timeout`. Affected rows get empty fields and the
  metric is still published.
- Successful responses are cached, including ones whose fields matched nothing. Failed
  requests are not.

The collection fails only when a SQL result has no column named in `params_from`, when
a field name collides with a result column, or when the collection itself is
cancelled. `metricule_lookups_total{collection,source,result}` counts each row's
outcome as `cached`, `fetched`, `failed`, or `skipped`. A lookup that starts failing
logs one warning, and logs again only when it recovers. Parameter values never appear
in logs, because a key is row data.

### `mapping`

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `value` | string | yes | — | Column name for SQL sources; RFC 9535 JSONPath for HTTP sources. For a histogram, the cumulative bucket count. An HTTP gauge may instead give a numeric constant; see [Constant values](#constant-values). |
| `buckets` | string | for `histogram` | — | Column or selector for the cumulative bucket bound (`le`). Rejected for other types. |
| `count` | string | for `histogram` | — | Column or selector for the total observation count. Rejected for other types. |
| `sum` | string | for `histogram` | — | Column or selector for the total observation sum. Rejected for other types. |
| `rows` | string | no | `""` | JSONPath selecting repeating elements for multi-series results. **HTTP sources only** — SQL results are already row-oriented. Empty means the result is one row. |
| `labels` | map | no | `{}` | Label name to column name (SQL) or selector (JSON). |
| `static_labels` | map | no | `{}` | Labels attached verbatim to every series. A name may not appear in both `labels` and `static_labels`. |
| `states` | list | for `state_set` | — | Allowed state values. Must be non-empty and free of duplicates. Rejected for `gauge` and `counter`. |
| `scale` | number | no | `1` | Multiplier for unit conversion, applied to the extracted value. For a histogram, applied to bucket bounds and the sum, not to counts. |
| `null` | enum | no | `fail` | Null handling: `fail` fails the collection, `omit` drops the affected sample and keeps the rest. |

Null is never coerced to zero (§12.4, AD-010). `fail` is the default precisely because
a fabricated zero is indistinguishable from a real one on a dashboard.

Selectors are RFC 9535 JSONPath, evaluated by `internal/selector`. Inside a `rows`
iteration, `value` and `labels` selectors are evaluated **relative to each selected
row**:

```yaml
mapping:
  rows: "$.workers[*]"
  value: "$.active_tasks"
  labels:
    worker: "$.name"
```

A selector used for a scalar must match exactly one value. Matching several is an error
rather than a silent "first match", because that would make sample values depend on JSON
ordering. Matching nothing is distinct from matching a present `null`: the null policy
applies only to the latter.

#### Constant values

On an `http` gauge, `value` may be a numeric literal instead of a selector. Every row
takes it as its sample, so the series set says which rows exist and the labels say what
they are:

```yaml
mapping:
  rows: "$.records[*]"
  value: 1
  labels:
    title: "$.title"
```

Selectors begin with `$`, so a literal is never mistaken for one. The constant must be
finite and non-zero: a zero would make every sample a fabricated zero (AD-010).
Counters, state sets, and histograms reject it, because their values must come from
the source. A row that leaves the response leaves the next snapshot. On a SQL source,
write `SELECT 1 AS value` instead. See
[ADR 0015](adr/0015-constant-http-values.md).

#### The `null:` key

YAML resolves a bare `null` mapping key to the null scalar rather than to the string
`"null"`. Metricule accepts the spelling the specification uses:

```yaml
mapping:
  value: value
  null: omit
```

Quoting it as `"null": omit` also works. This is the only key in the format with that
quirk; it is recorded in [ADR 0007](adr/0007-schema-validation-parity.md) because it
surprises people.

### `collect`

Omit the whole block and the metric polls on the inherited interval.

| Field | Type | Required | Default | Description |
|---|---|---|---|---|
| `mode` | enum | no | `poll` | `poll`, `notify`, or `auto`. |
| `interval` | duration | no | `defaults.collection.interval` | Poll period. `poll` mode only. |
| `timeout` | duration | no | `defaults.collection.timeout` | Bounds one collection. Must be positive. A timeout that is not shorter than `interval` produces a warning, because collections can then overlap continuously. |
| `channel` | string | for `notify`; for `auto` on a notifying source | — | PostgreSQL `NOTIFY` channel. Rejected in `poll` mode and on sources without notification support. |
| `fallback_interval` | duration | no | `defaults.collection.reconcile_interval` | Reconciliation period. Required and always set for `notify` and `auto`. |
| `require_notifications` | boolean | no | `false` | Fail startup instead of degrading when the source cannot deliver notifications. `notify` and `auto` only. |
| `debounce` | duration | no | `defaults.collection.debounce` | Collapses a burst of change signals into one refresh. Must not be negative. |
| `jitter` | duration | no | `defaults.collection.jitter` | Random offset added to scheduled collections, so unrelated metrics do not all query on the same tick. Must not be negative. |
| `watch.tables` | list | no | `[]` | Narrows change observation to these tables. `notify` and `auto` only. |
| `watch.events` | list | no | all | DML kinds to react to: `insert`, `update`, `delete`. `notify` and `auto` only. |

#### Modes

- **`poll`** — refresh every `interval`. Works with every source type. The only mode
  that needs no source support.
- **`notify`** — refresh when the source signals a change, *plus* reconcile every
  `fallback_interval`. Requires a source type that advertises notifications, which today
  means `postgres`. Reconciliation is mandatory and not optional tuning: notifications
  are invalidation signals, not a durable event log (AD-005), so a missed signal must be
  repaired by a periodic sweep. Startup logs when this degrades to reconcile-only; set
  `require_notifications: true` to fail instead.
- **`auto`** — use the best mechanism the adapter advertises, falling back through
  notifications, change tokens, and polling. On `postgres` this selects `LISTEN/NOTIFY`;
  on `sqlite` it compares `PRAGMA data_version` at the source's
  `change_check_interval`. Startup logs which mechanism was selected.
  `fallback_interval` applies as for `notify`. `require_notifications: true` makes
  change tokens insufficient: the source must deliver notifications.

`manual` and `cdc` appear in the specification as reserved names and are **rejected**
in v0.1 rather than accepted and ignored.

## Reloading

Send `SIGHUP` to reload the configuration without restarting the process:

```console
$ kill -HUP "$(pgrep -f 'metricule serve')"
# containers:
$ docker kill --signal=HUP metricule
```

Reload re-reads the same `--config` paths, re-lists any directories (so a file added
or removed takes effect), resolves secrets again, compiles plans, and
opens the new sources before retiring the old generation. If anything fails —
invalid YAML, a missing secret, an unrecognized key, an unreachable source — the
running configuration keeps serving and the reason is logged. There is no partial
reload.

| Reload behavior | Detail |
|---|---|
| Server block | Immutable for the process lifetime. Changing `listen` or any endpoint path requires a restart. |
| Metrics | Added metrics appear after their first collection; removed metrics disappear immediately. |
| Sources | New pools open first, old pools close after the swap. A source that fails to open aborts the reload. |
| Change watchers | Old watchers stop, new ones subscribe. A `reconnect` event forces reconciliation on the new generation. |
| Managed triggers | Applied for the new configuration. `cleanup_on_shutdown` runs only on process exit, never on reload. Setting `manage: false` leaves existing objects in place; remove them explicitly with `metricule triggers remove`. |
| Readiness | May return `503` briefly after the swap until each new plan has been attempted. `/metrics` stays available throughout. |
| Telemetry | Per-source reachability for removed sources is deleted. Historical counters remain, as counters do. |

Reload is whole-document: there is no per-source or per-metric patch operation and no
unauthenticated HTTP reload endpoint.

## Validation

Validation runs in two stages. Decoding comes first and reports syntax, type and
unknown-key problems; a file that fails to decode never reaches the semantic stage.
Semantic validation then reports *every* problem it finds in one pass, sorted by
configuration path, so the same invalid file always fails identically. Errors block
loading; warnings do not.

```text
error: metrics[1].name: duplicate metric name "app_users", already declared by metrics[0]
error: metrics[2].collect.mode: source type "sqlite" does not support notifications; use mode "auto" to use its change-token detection
warning: metrics[3].name: counters conventionally end with _total
```

Detected classes (§5.5):

| Class | Examples |
|---|---|
| Structure | unknown keys at any level, wrong YAML types, a second document, keys belonging to another source type |
| Multiple files | a file without `apiVersion` or `kind`, a source name declared in two files, `metadata`, `server`, or `defaults` declared in two files, an empty config directory, a file listed twice |
| Required fields | `apiVersion`, `kind`, at least one source, at least one metric, `name`, `help`, `type`, `source`, `mapping.value` |
| Duplicates and conflicts | duplicate metric names, duplicate states, a label in both `labels` and `static_labels`, colliding server paths |
| References | a metric naming an undeclared source, a request path outside `allowed_paths`, a source type with no adapter in this build |
| Naming | invalid metric and label names, the `metricule_` prefix, `_bucket` and `_sum` suffixes, the `__` label prefix, the generated `state` label |
| Collection | unsupported or reserved modes, `notify` without a channel, `auto` without a channel on a notifying source, `channel` or `watch` in the wrong mode, `require_notifications` outside `notify`/`auto`, unsupported watch events, negative durations |
| Adapter capability | `notify` on a source type that does not support it, a `query` block on an HTTP source, a `request` block on a SQL source, a non-GET method |
| Credentials | empty or ambiguous secret references, `bearer` without a token, `basic` without a username or password, `api_key` without a token or header, an `api_key` header that is malformed or `Authorization`, mismatched authentication fields |
| Selectors | malformed JSONPath in `value`, `rows`, or `labels` |
| Limits | non-positive limits, `max_series_per_metric` above `max_total_series`, more metrics than `max_metrics`, an idle pool above the open pool |

Not checked offline, by design: SQL syntax, result column names and types, JSON response
shape, and source reachability. Those need a live source — use
`metricule validate --online`.

## Known limitations

- Histograms, summaries, event-derived counters, expression evaluation, non-GET HTTP
  methods, and the `manual` and `cdc` collection modes are out of scope for M2.

## Examples

Validated in CI by `make validate-examples`, which runs `metricule validate` over
`examples/*.yaml` and `examples/*/*.yaml`:

| File | Shows |
|---|---|
| [`examples/reference.yaml`](../examples/reference.yaml) | The specification's §5.1 contract example |
| [`examples/postgres/metricule.yaml`](../examples/postgres/metricule.yaml) | Polling, `LISTEN`/`NOTIFY` with watch scope, opt-in managed triggers, a ledger-backed counter, TLS |
| [`examples/sqlite/metricule.yaml`](../examples/sqlite/metricule.yaml) | Read-only access, `auto` mode change detection, per-metric limits and `drop` policy |
| [`examples/http/metricule.yaml`](../examples/http/metricule.yaml) | Bearer authentication, a path allow-list, array extraction, unit scaling, `state_set` |
| [`examples/mysql/metricule.yaml`](../examples/mysql/metricule.yaml) | MySQL connection, aggregate and grouped metrics, polling |
| [`examples/histogram/metricule.yaml`](../examples/histogram/metricule.yaml) | Persisted cumulative buckets exposed as a Prometheus histogram |
| [`examples/sonarr/metricule.yaml`](../examples/sonarr/metricule.yaml) | `api_key` authentication, nested selectors, a Varken replacement ([notes](../examples/sonarr/README.md)) |
| [`examples/radarr/metricule.yaml`](../examples/radarr/metricule.yaml) | `api_key` authentication, nested selectors, a Varken replacement ([notes](../examples/radarr/README.md)) |
| [`examples/tautulli/metricule.yaml`](../examples/tautulli/metricule.yaml) | Another application's SQLite database read from inside its own image, `auto` change detection, a Varken replacement ([notes](../examples/tautulli/README.md)) |
| [`examples/seerr/metricule.yaml`](../examples/seerr/metricule.yaml) | An API's server-side counts reproduced in SQL, read from inside the application's image, a Varken replacement ([notes](../examples/seerr/README.md)) |
| [`examples/sonarr-postgres/metricule.yaml`](../examples/sonarr-postgres/metricule.yaml) | Sonarr's PostgreSQL database, quoted identifiers, managed triggers on another application's tables, one shared channel, an API source beside the database ([notes](../examples/sonarr-postgres/README.md)) |
| [`examples/radarr-postgres/metricule.yaml`](../examples/radarr-postgres/metricule.yaml) | Radarr's PostgreSQL database, quoted identifiers, managed triggers on another application's tables, one shared channel, an API source beside the database ([notes](../examples/radarr-postgres/README.md)) |

`schemas/testdata/` holds the fixtures behind the schema parity tests, split into
`valid`, `invalid-structural`, and `invalid-semantic`.
