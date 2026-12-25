# ADR 0015: An http gauge may take a constant value

Status: Accepted
Date: 2026-12-25

## Context

Some metrics measure only that a row exists. Varken exported `varken_radarr_hash` and
`varken_sonarr_hash` with one series per queue item, labelled with the item's details,
and value 1, which came from coercing its non-numeric `hash` field. Dashboards count or
sum those series.

A SQL metric can state this with `SELECT 1 AS value`. An `http` metric cannot, because
`mapping.value` must be a JSONPath, and RFC 9535 has no literal results. Radarr and
Sonarr queue records hold no field that is always true, and their databases do not
store the queue, so no source can supply the 1.

## Decision

On an `http` metric, `mapping.value` may be a finite numeric literal instead of a
selector. Every row takes it as its sample, and labels still resolve per row.

- **Recognition.** `source.ConstantValue` defines the form once, for both config
  validation and the adapter. Selectors begin with `$`, so a literal never collides
  with one. A non-finite literal such as `Inf` is not a constant and fails as an invalid
  selector.
- **Placement.** The HTTP adapter writes the constant into the value column it already
  produces, keyed by the literal string (ADR 0008). The mapper is unchanged.
- **Scope.** Only `gauge` metrics may use a constant. A counter must come from a
  persisted cumulative value, and a state set needs a state. A zero constant is
  rejected, because every sample would be a fabricated zero (AD-010).
- **SQL metrics are unchanged.** There, `value` stays a column name, and SQL already
  expresses constants.

## Consequences

- Row-presence metrics, such as Varken's per-item hashes, are expressible over HTTP.
- An item that leaves the source's response disappears from the next snapshot instead
  of being set to 0, as Varken did. `count` and `sum` agree.
- The JSON Schema accepts a number for `value`, because YAML decodes an unquoted `1`
  into the string field Go validates.
