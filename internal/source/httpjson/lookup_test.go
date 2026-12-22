package httpjson_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/teagan42/metricule/internal/source"
)

// Answers like Tautulli's get_geoip_lookup: a success envelope for a public
// address and an error envelope, still HTTP 200, for anything else.
func geoipServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/api/v2" || q.Get("cmd") != "get_geoip_lookup" {
			t.Errorf("unexpected request %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		if got := r.Header.Get("X-Api-Key"); got != "k" {
			t.Errorf("X-Api-Key = %q, want k", got)
		}
		w.Header().Set("Content-Type", "application/json")
		if q.Get("ip_address") != "8.8.8.8" {
			_, _ = w.Write([]byte(`{"response":{"result":"error","message":"Failed","data":{}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"response":{"result":"success","message":null,"data":{
			"city":"Mountain View","latitude":37.386,"longitude":-122.0838,"accuracy":null}}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func lookupSource(t *testing.T, base string) source.LookupSource {
	t.Helper()
	s := newSource(t, source.HTTPSettings{
		BaseURL: base, AuthType: "api_key", APIKeyHeader: "X-Api-Key", Token: "k",
		AllowedPaths: []string{"/api/v2"},
	})
	ls, ok := s.(source.LookupSource)
	if !ok || !s.Capabilities().Lookups {
		t.Fatal("http source does not implement lookups")
	}
	return ls
}

var geoipDef = source.LookupDefinition{
	MetricName: "streams",
	Path:       "/api/v2",
	Params:     map[string]string{"cmd": "get_geoip_lookup"},
	Dynamic:    []string{"ip_address"},
	Fields: map[string]string{
		"latitude": "$.response.data.latitude",
		"city":     "$.response.data.city",
		"accuracy": "$.response.data.accuracy",
	},
}

func TestLookupResolvesFieldsPerCall(t *testing.T) {
	ls := lookupSource(t, geoipServer(t).URL)
	spec, err := ls.CompileLookup(geoipDef)
	if err != nil {
		t.Fatalf("CompileLookup: %v", err)
	}

	row, err := ls.Lookup(context.Background(), spec, map[string]string{"ip_address": "8.8.8.8"})
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if row["latitude"] != 37.386 || row["city"] != "Mountain View" {
		t.Errorf("row = %v, want latitude 37.386 and city Mountain View", row)
	}
	if v, ok := row["accuracy"]; !ok || v != nil {
		t.Errorf("accuracy = %v (present %v), want a present null", v, ok)
	}

	row, err = ls.Lookup(context.Background(), spec, map[string]string{"ip_address": "10.0.0.5"})
	if err != nil {
		t.Fatalf("an error envelope is a valid response, got %v", err)
	}
	if len(row) != 0 {
		t.Errorf("row = %v, want no matched fields", row)
	}

	if _, err := ls.Lookup(context.Background(), spec, map[string]string{"cmd": "delete_all"}); err == nil ||
		!strings.Contains(err.Error(), `lookup parameter "cmd" is not declared`) {
		t.Errorf("undeclared parameter err = %v", err)
	}
}

func TestLookupDescribeOmitsParameterValues(t *testing.T) {
	ls := lookupSource(t, geoipServer(t).URL)
	spec, err := ls.CompileLookup(geoipDef)
	if err != nil {
		t.Fatalf("CompileLookup: %v", err)
	}
	got := spec.Describe()
	if strings.Contains(got, "get_geoip_lookup") {
		t.Errorf("Describe() = %q leaks a parameter value", got)
	}
	if !strings.Contains(got, "dynamic=[ip_address]") || !strings.Contains(got, "fields=[accuracy,city,latitude]") {
		t.Errorf("Describe() = %q, want dynamic keys and field names", got)
	}
}

func TestCompileLookupRejections(t *testing.T) {
	ls := lookupSource(t, "http://app.invalid")
	cases := map[string]struct {
		mutate func(*source.LookupDefinition)
		want   string
	}{
		"dynamic_also_static": {
			func(d *source.LookupDefinition) { d.Dynamic = []string{"cmd"} },
			"params_from.cmd: parameter is also set in request.params",
		},
		"path_not_allowed": {
			func(d *source.LookupDefinition) { d.Path = "/api/v3" },
			"is not in allowed_paths",
		},
		"no_fields": {
			func(d *source.LookupDefinition) { d.Fields = nil },
			"at least one field is required",
		},
		"bad_selector": {
			func(d *source.LookupDefinition) { d.Fields = map[string]string{"city": "response.city"} },
			"lookup fields.city",
		},
		"no_dynamic": {
			func(d *source.LookupDefinition) { d.Dynamic = nil },
			"at least one parameter is required",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			def := geoipDef
			tc.mutate(&def)
			if _, err := ls.CompileLookup(def); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}
