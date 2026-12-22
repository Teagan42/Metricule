# ADR 0014: Per-row lookups enrich SQL results from an http source

Status: Accepted
Date: 2026-12-20

## Context

Some labels depend on data the database does not hold. Tautulli stores each stream's
IP address in `sessions`, but its location comes only from Tautulli's
`get_geoip_lookup` API, one address per call. Varken exported that location as the
`latitude` and `longitude` labels on `varken_tautulli_hash`, and geomap dashboards
depend on them.

A metric could not express this. An `http` metric sends one fixed request per
collection, its parameters are literal strings, and no metric can read another
source's rows.

## Decision

A metric on a SQL source may declare `lookups`. Each names an `http` source, a
request, `params_from` (request parameter to result column), and `fields` (output
column to a JSONPath). After the query and before mapping, the collector calls the
lookup source once per distinct parameter set and adds the fields to every row.
`mapping` reads them as ordinary columns.

- **Contract.** `source.LookupSource` is a new optional interface, advertised by
  `Capabilities.Lookups` and declared for `http`. Like `Query`, a lookup is compiled at
  startup. Its spec fixes which parameters a call may supply, so a row cannot add
  arbitrary parameters.
- **Placement.** `internal/lookup` holds the enricher and imports only `source` and
  `telemetry`. The runtime collector runs it, so the scheduler and mapper stay
  source-agnostic (P7), and a scrape never waits on a lookup (P2).
- **Bounds (P5).** One `timeout` covers all of a collection's lookups and must be
  shorter than `collect.timeout`. Responses are cached for `cache_ttl` in a cache of at
  most `max_cache_entries`. The first failed request halts further requests until the
  next collection.
- **Failure (P3).** A missing, null, failed, or skipped lookup sets its fields to empty
  strings, and the metric is still published. It never fabricates a value and never
  fails the base metric. Only configuration mismatches the result reveals fail the
  collection: a missing key column, or a field that collides with a result column.
- **Optional lookups.** `optional: true` lets a deployment ship the lookup and enable
  it with a credential. A source used only by optional lookups that cannot be built
  (for example, its token's environment variable is unset) is skipped with a warning,
  and its lookups fill empty fields.
- **Visibility (P9).** `metricule_lookups_total{collection,source,result}` counts
  `cached`, `fetched`, `failed`, and `skipped` rows. The enricher logs once when it
  starts failing and once when it recovers, and never logs parameter values.

## Consequences

- One shipped configuration serves both cases: the Tautulli example adds geo labels
  when `TAUTULLI_API_KEY` is set, and runs unchanged without it.
- Lookups attach only to SQL metrics, because only SQL results name their columns. An
  `http` metric's columns are its selectors.
- Requests run sequentially. A large set of new keys can exhaust the budget, and the
  cache fills in over the next collections. A concurrency setting can be added later
  without changing the contract.
- Cached failures are not kept, so a down upstream costs one request per collection,
  bounded by `timeout`.
- Empty label values are dropped by Prometheus, so a series gains its geo labels once a
  lookup succeeds. That changes its identity once, the same way any label change does.
