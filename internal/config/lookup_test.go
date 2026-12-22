package config

import (
	"strings"
	"testing"
	"time"

	"github.com/teagan42/metricule/internal/source"
)

// Builds a document with a sqlite source, an http lookup source, and one metric
// whose lookups block is the supplied text, indented four spaces.
func lookupDoc(lookups string) string {
	return `apiVersion: metricule.io/v1alpha1
kind: Exporter
sources:
  db:
    type: sqlite
    path: /data/app.db
  api:
    type: http
    base_url: http://app:8080
    allowed_paths: [/geo]
metrics:
  - name: app_streams
    help: Streams
    type: gauge
    source: db
    query:
      sql: SELECT 1 AS value, ip
    lookups:
` + lookups + `    mapping:
      value: value
      labels:
        city: city
    collect:
      mode: poll
      interval: 30s
      timeout: 5s
`
}

const validLookup = `      - source: api
        request:
          path: /geo
        params_from:
          ip: ip
        fields:
          city: "$.city"
`

func TestLookupDefaults(t *testing.T) {
	cfg, _, err := Parse([]byte(lookupDoc(validLookup)), source.CapabilitiesFor)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	l := cfg.Metrics[0].Lookups[0]
	checkString(t, "request.method", l.Request.Method, "GET")
	checkDuration(t, "cache_ttl", l.CacheTTL, time.Hour)
	checkDuration(t, "timeout", l.Timeout, 2*time.Second)
	if l.MaxCacheEntries != 1000 {
		t.Errorf("max_cache_entries = %d, want 1000", l.MaxCacheEntries)
	}
	if l.Optional {
		t.Error("optional defaulted to true; a lookup must be required unless stated")
	}
}

func TestLookupValidation(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		path string
		want string
	}{
		{
			name: "unknown_source",
			doc:  lookupDoc(strings.Replace(validLookup, "source: api", "source: geo", 1)),
			path: "metrics[0].lookups[0].source",
			want: `unknown source "geo"`,
		},
		{
			name: "non_http_source",
			doc:  lookupDoc(strings.Replace(validLookup, "source: api", "source: db", 1)),
			path: "metrics[0].lookups[0].source",
			want: "lookups require an http source",
		},
		{
			name: "path_not_allowed",
			doc:  lookupDoc(strings.Replace(validLookup, "path: /geo", "path: /admin", 1)),
			path: "metrics[0].lookups[0].request.path",
			want: "is not in the source's allowed_paths",
		},
		{
			name: "params_from_missing",
			doc:  lookupDoc(strings.Replace(validLookup, "        params_from:\n          ip: ip\n", "", 1)),
			path: "metrics[0].lookups[0].params_from",
			want: "at least one parameter is required",
		},
		{
			name: "param_static_and_dynamic",
			doc: lookupDoc(strings.Replace(validLookup, "path: /geo\n",
				"path: /geo\n          params:\n            ip: 1.1.1.1\n", 1)),
			path: "metrics[0].lookups[0].params_from.ip",
			want: `parameter "ip" is also set in request.params`,
		},
		{
			name: "field_bad_selector",
			doc:  lookupDoc(strings.Replace(validLookup, `"$.city"`, `"city"`, 1)),
			path: "metrics[0].lookups[0].fields.city",
			want: "",
		},
		{
			name: "field_duplicated_across_lookups",
			doc:  lookupDoc(validLookup + validLookup),
			path: "metrics[0].lookups[1].fields.city",
			want: `field "city" is already produced by metrics[0].lookups[0]`,
		},
		{
			name: "timeout_not_shorter_than_collection",
			doc:  lookupDoc(validLookup + "        timeout: 5s\n"),
			path: "metrics[0].lookups[0].timeout",
			want: "5s must be shorter than collect.timeout 5s",
		},
		{
			name: "cache_entries_zero",
			doc:  lookupDoc(validLookup + "        max_cache_entries: 0\n"),
			path: "metrics[0].lookups[0].max_cache_entries",
			want: "must be greater than zero",
		},
		{
			name: "http_metric_key_not_a_selector",
			doc:  httpDoc("", strings.Replace(httpLookupMetric, `ip: "$.ip"`, `ip: ip`, 1)),
			path: "metrics[0].lookups[0].params_from.ip",
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ds := parseInvalid(t, tc.doc)
			requireDiagnostic(t, ds, tc.path, tc.want)
		})
	}
}

const httpLookupMetric = `  - name: app_thing
    help: A thing
    type: gauge
    source: api
    request:
      path: /status
    lookups:
      - source: api
        request:
          path: /geo
        params_from:
          ip: "$.ip"
        fields:
          city: "$.city"
    mapping:
      rows: "$.clients[*]"
      value: "$.value"
      labels:
        client: "$.name"
        city: city
`

// An http metric keys on a selector and reads lookup fields by name.
func TestLookupOnHTTPMetric(t *testing.T) {
	if _, _, err := Parse([]byte(httpDoc("", httpLookupMetric)), source.CapabilitiesFor); err != nil {
		t.Fatalf("parse: %v", err)
	}
}

func TestLookupRejectsUnknownKeys(t *testing.T) {
	_, _, err := Parse([]byte(lookupDoc(validLookup+"        retries: 3\n")), source.CapabilitiesFor)
	if err == nil || !strings.Contains(err.Error(), "field retries not found") {
		t.Errorf("err = %v, want unknown-key rejection", err)
	}
}
