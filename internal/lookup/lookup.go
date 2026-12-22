// Package lookup enriches result rows with fields fetched per row from a lookup
// source, such as a GeoIP endpoint keyed by a row's IP address (ADR 0014).
//
// Enrichment runs during collection, between the query and mapping, so a scrape
// never waits on a lookup (P2). It is bounded three ways (P5): one time budget per
// collection, a TTL cache with a fixed entry cap, and a halt after the first failed
// request in a collection. A row whose lookup is skipped, fails, or matches nothing
// receives empty fields rather than invented values (P3), and the base metric is
// still published.
package lookup

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/teagan42/metricule/internal/source"
	"github.com/teagan42/metricule/internal/telemetry"
)

// Recorder receives lookup outcome counts. *telemetry.Metrics implements it.
type Recorder interface {
	LookupsCompleted(collection, source string, result telemetry.LookupResult, n int)
}

// Spec configures one lookup attached to one collection.
type Spec struct {
	Collection string
	SourceID   string
	// Source is nil for an optional lookup whose source could not be built; every
	// row then receives empty fields.
	Source source.LookupSource
	Query  source.QuerySpec
	// ParamsFrom maps a request parameter to the result column supplying its value.
	ParamsFrom map[string]string
	// Fields are the output columns the lookup adds to every row.
	Fields     []string
	TTL        time.Duration
	MaxEntries int
	// Timeout is the budget for all of one collection's lookups together.
	Timeout time.Duration
	// Recorder may be nil, as in `metricule test`.
	Recorder Recorder
	Logger   *slog.Logger
	Now      func() time.Time
}

// Enricher applies one lookup to result sets. Safe for concurrent use.
type Enricher struct {
	spec   Spec
	params []string

	mu    sync.Mutex
	cache map[string]entry
	// failing suppresses repeat warnings until a request succeeds again.
	failing bool
}

type entry struct {
	fields  source.Row
	expires time.Time
}

// New returns an enricher with an empty cache.
func New(spec Spec) *Enricher {
	params := make([]string, 0, len(spec.ParamsFrom))
	for name := range spec.ParamsFrom {
		params = append(params, name)
	}
	sort.Strings(params)
	return &Enricher{spec: spec, params: params, cache: make(map[string]entry)}
}

// Enrich adds the lookup's fields to every row of rs.
//
// Returns an error only for a configuration mismatch the result reveals, or when
// the collection itself is cancelled; lookup failures leave fields empty instead.
func (e *Enricher) Enrich(ctx context.Context, rs source.ResultSet) (source.ResultSet, error) {
	for _, c := range rs.Columns {
		for _, f := range e.spec.Fields {
			if c.Name == f {
				return rs, fmt.Errorf("lookup on source %q: field %q collides with a result column", e.spec.SourceID, f)
			}
		}
	}

	budget, cancel := context.WithTimeout(ctx, e.spec.Timeout)
	defer cancel()

	counts := map[telemetry.LookupResult]int{}
	halted := e.spec.Source == nil
	var failure error
	for _, row := range rs.Rows {
		params, ok, err := e.rowParams(row)
		if err != nil {
			return rs, err
		}
		var fields source.Row
		switch {
		case !ok:
			counts[telemetry.LookupSkipped]++
		default:
			key := cacheKey(e.params, params)
			if cached, hit := e.cached(key); hit {
				fields = cached
				counts[telemetry.LookupCached]++
				break
			}
			if halted {
				counts[telemetry.LookupSkipped]++
				break
			}
			fetched, lerr := e.spec.Source.Lookup(budget, e.spec.Query, params)
			switch {
			case lerr == nil:
				e.store(key, fetched)
				fields = fetched
				counts[telemetry.LookupFetched]++
			case ctx.Err() != nil:
				return rs, fmt.Errorf("lookup on source %q: %w", e.spec.SourceID, ctx.Err())
			case budget.Err() != nil:
				halted = true
				failure = fmt.Errorf("lookup budget of %s exhausted", e.spec.Timeout)
				counts[telemetry.LookupSkipped]++
			default:
				halted = true
				failure = lerr
				counts[telemetry.LookupFailed]++
			}
		}
		e.apply(row, fields)
	}

	for _, f := range e.spec.Fields {
		rs.Columns = append(rs.Columns, source.Column{Name: f, Type: "lookup"})
	}
	e.record(counts)
	e.report(failure, counts[telemetry.LookupFetched] > 0)
	return rs, nil
}

// Builds a row's request parameters. ok is false when any key value is empty or
// null, which has nothing to look up.
func (e *Enricher) rowParams(row source.Row) (map[string]string, bool, error) {
	params := make(map[string]string, len(e.params))
	for _, name := range e.params {
		column := e.spec.ParamsFrom[name]
		raw, present := row[column]
		if !present {
			return nil, false, fmt.Errorf("lookup on source %q: params_from.%s: result has no field %q",
				e.spec.SourceID, name, column)
		}
		value, ok := paramValue(raw)
		if !ok {
			return nil, false, nil
		}
		params[name] = value
	}
	return params, true, nil
}

func paramValue(v any) (string, bool) {
	switch t := v.(type) {
	case nil:
		return "", false
	case string:
		return t, t != ""
	case []byte:
		return string(t), len(t) > 0
	default:
		return fmt.Sprint(t), true
	}
}

// Sets every field, using an empty string where the lookup produced nothing, so the
// mapping engine finds the column on every row.
func (e *Enricher) apply(row source.Row, fields source.Row) {
	for _, f := range e.spec.Fields {
		v, ok := fields[f]
		if !ok || v == nil {
			v = ""
		}
		row[f] = v
	}
}

func (e *Enricher) cached(key string) (source.Row, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ent, ok := e.cache[key]
	if !ok {
		return nil, false
	}
	if !e.spec.Now().Before(ent.expires) {
		delete(e.cache, key)
		return nil, false
	}
	return ent.fields, true
}

// Stores a response, evicting expired entries and then the soonest-expiring one
// when the cache is full.
func (e *Enricher) store(key string, fields source.Row) {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.spec.Now()
	if _, exists := e.cache[key]; !exists && len(e.cache) >= e.spec.MaxEntries {
		for k, ent := range e.cache {
			if !now.Before(ent.expires) {
				delete(e.cache, k)
			}
		}
		if len(e.cache) >= e.spec.MaxEntries {
			var oldest string
			var at time.Time
			for k, ent := range e.cache {
				if oldest == "" || ent.expires.Before(at) {
					oldest, at = k, ent.expires
				}
			}
			delete(e.cache, oldest)
		}
	}
	e.cache[key] = entry{fields: fields, expires: now.Add(e.spec.TTL)}
}

func (e *Enricher) record(counts map[telemetry.LookupResult]int) {
	if e.spec.Recorder == nil {
		return
	}
	for result, n := range counts {
		e.spec.Recorder.LookupsCompleted(e.spec.Collection, e.spec.SourceID, result, n)
	}
}

// Logs the transition into and out of failure once each, rather than on every
// collection, because change-driven plans can collect every few seconds.
func (e *Enricher) report(failure error, recovered bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	attrs := []any{"collection", e.spec.Collection, "source", e.spec.SourceID, "lookup", e.spec.Query.Describe()}
	switch {
	case failure != nil && !e.failing:
		e.failing = true
		e.spec.Logger.Warn("lookup failing; affected rows have empty lookup fields",
			append(attrs, "error", failure)...)
	case failure == nil && recovered && e.failing:
		e.failing = false
		e.spec.Logger.Info("lookup recovered", attrs...)
	}
}

// Joins parameters in name order, so equal parameter sets share one cache entry.
func cacheKey(names []string, params map[string]string) string {
	var b strings.Builder
	for _, name := range names {
		b.WriteString(name)
		b.WriteByte(0)
		b.WriteString(params[name])
		b.WriteByte(0)
	}
	return b.String()
}
