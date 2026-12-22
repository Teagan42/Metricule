package runtime_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/teagan42/metricule/internal/config"
	"github.com/teagan42/metricule/internal/runtime"
	"github.com/teagan42/metricule/internal/source"
)

// Proves an http metric can key a lookup on a selector it does not export, and read
// the lookup's field as a label, with a row lacking the key left unenriched.
func TestHTTPMetricLookup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/clients":
			_, _ = w.Write([]byte(`{"clients":[
				{"name":"a","ip":"8.8.8.8","bytes":10},
				{"name":"b","bytes":20}]}`))
		case "/geo":
			if r.URL.Query().Get("ip") != "8.8.8.8" {
				t.Errorf("lookup ip = %q, want 8.8.8.8", r.URL.Query().Get("ip"))
			}
			_, _ = w.Write([]byte(`{"city":"Mountain View"}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	doc := `apiVersion: metricule.io/v1alpha1
kind: Exporter
sources:
  api:
    type: http
    base_url: ` + srv.URL + `
metrics:
  - name: client_bytes
    help: Bytes per client
    type: gauge
    source: api
    request:
      path: /clients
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
      value: "$.bytes"
      labels:
        client: "$.name"
        city: city
`
	cfg, _, err := config.Parse([]byte(doc), source.CapabilitiesFor)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	report, err := runtime.CollectOnce(context.Background(), cfg, "client_bytes", nil)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	for _, want := range []string{
		`client_bytes{city="Mountain View",client="a"} 10`,
		`client_bytes{city="",client="b"} 20`,
	} {
		if !strings.Contains(report.Exposition, want) {
			t.Errorf("exposition missing %q:\n%s", want, report.Exposition)
		}
	}
	if strings.Contains(report.Exposition, "8.8.8.8") {
		t.Errorf("the unexported key leaked into the exposition:\n%s", report.Exposition)
	}
}
