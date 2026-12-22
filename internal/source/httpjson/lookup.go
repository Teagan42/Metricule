package httpjson

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/teagan42/metricule/internal/selector"
	"github.com/teagan42/metricule/internal/source"
)

// lookupSpec is a compiled parameterized GET plus the selectors for its fields.
type lookupSpec struct {
	query   *querySpec
	dynamic map[string]struct{}
	fields  map[string]*selector.Selector
}

// Describe names the request and its parameter keys, never their values: a lookup
// key is row data, such as a client IP address (§11.3).
func (l *lookupSpec) Describe() string {
	return fmt.Sprintf("%s dynamic=[%s] fields=[%s]",
		l.query.Describe(), strings.Join(sortedLabelNames(l.dynamic), ","),
		strings.Join(sortedLabelNames(l.fields), ","))
}

// CompileLookup validates a lookup's request and field selectors.
func (s *Source) CompileLookup(def source.LookupDefinition) (source.QuerySpec, error) {
	fail := func(field string, err error) (source.QuerySpec, error) {
		return nil, fmt.Errorf("metric %q source %q: lookup %s: %w", def.MetricName, s.id, field, err)
	}

	if def.Method != "" && def.Method != http.MethodGet {
		return fail("request.method", fmt.Errorf("only GET is supported in v0.1, got %q", def.Method))
	}
	u, err := s.resolvePath(def.Path)
	if err != nil {
		return fail("request.path", err)
	}
	if len(def.Dynamic) == 0 {
		return fail("params_from", errors.New("at least one parameter is required"))
	}
	dynamic := make(map[string]struct{}, len(def.Dynamic))
	for _, name := range def.Dynamic {
		if _, static := def.Params[name]; static {
			return fail("params_from."+name, errors.New("parameter is also set in request.params"))
		}
		dynamic[name] = struct{}{}
	}
	if len(def.Params) > 0 {
		q := make(url.Values, len(def.Params))
		for k, v := range def.Params {
			q.Set(k, v)
		}
		u.RawQuery = q.Encode()
	}
	headers, err := mergeHeaders(s.settings.Headers, def.Headers)
	if err != nil {
		return fail("request.headers", err)
	}
	if len(def.Fields) == 0 {
		return fail("fields", errors.New("at least one field is required"))
	}
	fields := make(map[string]*selector.Selector, len(def.Fields))
	for name, raw := range def.Fields {
		sel, perr := selector.Parse(raw)
		if perr != nil {
			return fail("fields."+name, perr)
		}
		fields[name] = sel
	}

	return &lookupSpec{
		query: &querySpec{
			sourceID:   s.id,
			metricName: def.MetricName,
			url:        u,
			headers:    headers,
		},
		dynamic: dynamic,
		fields:  fields,
	}, nil
}

// Lookup performs one parameterized request and resolves its fields.
//
// Shares Query's transport, retry, and response bounds, so a lookup can never read
// more than max_response_bytes or follow a redirect Query would refuse.
func (s *Source) Lookup(ctx context.Context, spec source.QuerySpec, params map[string]string) (source.Row, error) {
	l, ok := spec.(*lookupSpec)
	if !ok {
		return nil, fmt.Errorf("source %q: lookup spec %T was not compiled by this adapter", s.id, spec)
	}
	if l.query.sourceID != s.id {
		return nil, fmt.Errorf("source %q: lookup spec belongs to source %q", s.id, l.query.sourceID)
	}

	call := *l.query
	u := *call.url
	q := u.Query()
	for name, value := range params {
		if _, ok := l.dynamic[name]; !ok {
			return nil, fmt.Errorf("source %q: lookup parameter %q is not declared in params_from", s.id, name)
		}
		q.Set(name, value)
	}
	u.RawQuery = q.Encode()
	call.url = &u

	doc, err := s.fetch(ctx, &call)
	if err != nil {
		return nil, err
	}

	row := make(source.Row, len(l.fields))
	for _, name := range sortedLabelNames(l.fields) {
		sel := l.fields[name]
		raw, serr := sel.SelectOne(doc)
		switch {
		case errors.Is(serr, selector.ErrNotFound):
			continue
		case serr != nil:
			return nil, fmt.Errorf("metric %q source %q: lookup fields.%s: %w", call.metricName, s.id, name, serr)
		}
		v, _, cerr := convert(raw)
		if cerr != nil {
			return nil, fmt.Errorf("metric %q source %q: lookup fields.%s %s: %w", call.metricName, s.id, name, sel, cerr)
		}
		row[name] = v
	}
	return row, nil
}
