package lookup_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teagan42/metricule/internal/lookup"
	"github.com/teagan42/metricule/internal/source"
	"github.com/teagan42/metricule/internal/telemetry"
)

// fakeSource answers lookups from fn and records every parameter set it was asked.
type fakeSource struct {
	fn func(ctx context.Context, params map[string]string) (source.Row, error)

	mu    sync.Mutex
	calls []string
}

func (f *fakeSource) ID() string                        { return "api" }
func (f *fakeSource) Type() string                      { return "fake" }
func (f *fakeSource) Capabilities() source.Capabilities { return source.Capabilities{Lookups: true} }
func (f *fakeSource) Open(context.Context) error        { return nil }
func (f *fakeSource) Health(context.Context) error      { return nil }
func (f *fakeSource) Close() error                      { return nil }
func (f *fakeSource) CompileLookup(source.LookupDefinition) (source.QuerySpec, error) {
	return spec{}, nil
}
func (f *fakeSource) CompileQuery(source.QueryDefinition) (source.QuerySpec, error) {
	return nil, errors.New("not a query source")
}
func (f *fakeSource) Query(context.Context, source.QueryRequest) (source.ResultSet, error) {
	return source.ResultSet{}, errors.New("not a query source")
}

func (f *fakeSource) Lookup(ctx context.Context, _ source.QuerySpec, params map[string]string) (source.Row, error) {
	f.mu.Lock()
	f.calls = append(f.calls, params["ip"])
	f.mu.Unlock()
	return f.fn(ctx, params)
}

func (f *fakeSource) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type spec struct{}

func (spec) Describe() string { return "GET /geo" }

type recorder struct {
	mu     sync.Mutex
	counts map[telemetry.LookupResult]int
}

func (r *recorder) LookupsCompleted(_, _ string, result telemetry.LookupResult, n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counts[result] += n
}

func (r *recorder) get(result telemetry.LookupResult) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.counts[result]
}

// clock is a settable time source, so TTL expiry is driven by the test.
type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

// geo answers every address with a city derived from it.
func geo(_ context.Context, params map[string]string) (source.Row, error) {
	return source.Row{"latitude": 1.5, "city": "city-" + params["ip"]}, nil
}

func newEnricher(t *testing.T, src *fakeSource, c *clock, rec *recorder, mutate func(*lookup.Spec)) *lookup.Enricher {
	t.Helper()
	s := lookup.Spec{
		Collection: "streams",
		SourceID:   "api",
		Query:      spec{},
		ParamsFrom: map[string]string{"ip": "ip_address"},
		Fields:     []string{"city", "latitude"},
		TTL:        time.Hour,
		MaxEntries: 100,
		Timeout:    time.Second,
		Recorder:   rec,
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:        c.Now,
	}
	if src != nil {
		s.Source = src
	}
	if mutate != nil {
		mutate(&s)
	}
	return lookup.New(s)
}

func rows(ips ...any) source.ResultSet {
	rs := source.ResultSet{Columns: []source.Column{{Name: "ip_address"}}}
	for _, ip := range ips {
		rs.Rows = append(rs.Rows, source.Row{"ip_address": ip})
	}
	return rs
}

func newRecorder() *recorder { return &recorder{counts: map[telemetry.LookupResult]int{}} }

func TestEnrichAddsFieldsAndCachesByKey(t *testing.T) {
	src := &fakeSource{fn: geo}
	c := &clock{now: time.Unix(1000, 0)}
	rec := newRecorder()
	e := newEnricher(t, src, c, rec, nil)

	rs, err := e.Enrich(context.Background(), rows("1.1.1.1", "1.1.1.1", "8.8.8.8"))
	if err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if got := src.callCount(); got != 2 {
		t.Errorf("requests = %d, want one per distinct address (2)", got)
	}
	if got := rs.Rows[2]["city"]; got != "city-8.8.8.8" {
		t.Errorf("row 2 city = %v, want city-8.8.8.8", got)
	}
	if got := rs.Rows[0]["latitude"]; got != 1.5 {
		t.Errorf("row 0 latitude = %v, want 1.5", got)
	}
	if n := len(rs.Columns); n != 3 {
		t.Errorf("columns = %d, want the key plus two fields", n)
	}

	c.now = c.now.Add(59 * time.Minute)
	if _, err := e.Enrich(context.Background(), rows("1.1.1.1")); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if got := src.callCount(); got != 2 {
		t.Errorf("requests within TTL = %d, want the cached answer (2)", got)
	}

	c.now = c.now.Add(2 * time.Minute)
	if _, err := e.Enrich(context.Background(), rows("1.1.1.1")); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if got := src.callCount(); got != 3 {
		t.Errorf("requests after TTL = %d, want a refetch (3)", got)
	}

	if got := rec.get(telemetry.LookupFetched); got != 3 {
		t.Errorf("fetched = %d, want 3", got)
	}
	if got := rec.get(telemetry.LookupCached); got != 2 {
		t.Errorf("cached = %d, want 2", got)
	}
}

func TestEnrichEmptyKeyAndNullFieldsAreEmpty(t *testing.T) {
	src := &fakeSource{fn: func(context.Context, map[string]string) (source.Row, error) {
		// latitude matched null, city matched nothing.
		return source.Row{"latitude": nil}, nil
	}}
	rec := newRecorder()
	e := newEnricher(t, src, &clock{now: time.Unix(0, 0)}, rec, nil)

	rs, err := e.Enrich(context.Background(), rows("", nil, "10.0.0.5"))
	if err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if got := src.callCount(); got != 1 {
		t.Errorf("requests = %d, want none for empty or null keys (1)", got)
	}
	for i, row := range rs.Rows {
		if row["latitude"] != "" || row["city"] != "" {
			t.Errorf("row %d fields = %v / %v, want empty strings", i, row["latitude"], row["city"])
		}
	}
	if got := rec.get(telemetry.LookupSkipped); got != 2 {
		t.Errorf("skipped = %d, want 2", got)
	}
}

func TestEnrichFailureHaltsCollectionAndIsNotCached(t *testing.T) {
	src := &fakeSource{fn: func(context.Context, map[string]string) (source.Row, error) {
		return nil, errors.New("unexpected status 401 Unauthorized")
	}}
	rec := newRecorder()
	e := newEnricher(t, src, &clock{now: time.Unix(0, 0)}, rec, nil)

	rs, err := e.Enrich(context.Background(), rows("1.1.1.1", "8.8.8.8", "9.9.9.9"))
	if err != nil {
		t.Fatalf("a failed lookup must not fail the collection: %v", err)
	}
	if got := src.callCount(); got != 1 {
		t.Errorf("requests = %d, want a halt after the first failure (1)", got)
	}
	if rs.Rows[2]["city"] != "" {
		t.Errorf("fields after a failure = %v, want empty", rs.Rows[2]["city"])
	}
	if rec.get(telemetry.LookupFailed) != 1 || rec.get(telemetry.LookupSkipped) != 2 {
		t.Errorf("counts = %v, want 1 failed and 2 skipped", rec.counts)
	}

	if _, err := e.Enrich(context.Background(), rows("1.1.1.1")); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if got := src.callCount(); got != 2 {
		t.Errorf("requests = %d, want the failure retried next collection (2)", got)
	}
}

func TestEnrichBudgetExhaustionDegradesFields(t *testing.T) {
	src := &fakeSource{fn: func(ctx context.Context, _ map[string]string) (source.Row, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	rec := newRecorder()
	e := newEnricher(t, src, &clock{now: time.Unix(0, 0)}, rec, func(s *lookup.Spec) {
		s.Timeout = 10 * time.Millisecond
	})

	rs, err := e.Enrich(context.Background(), rows("1.1.1.1", "8.8.8.8"))
	if err != nil {
		t.Fatalf("an exhausted budget must not fail the collection: %v", err)
	}
	if got := src.callCount(); got != 1 {
		t.Errorf("requests = %d, want none after the budget ran out (1)", got)
	}
	if rs.Rows[1]["city"] != "" {
		t.Errorf("fields = %v, want empty", rs.Rows[1]["city"])
	}
	if got := rec.get(telemetry.LookupSkipped); got != 2 {
		t.Errorf("skipped = %d, want 2", got)
	}
}

func TestEnrichCancelledCollectionFails(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	src := &fakeSource{fn: func(context.Context, map[string]string) (source.Row, error) {
		cancel()
		return nil, context.Canceled
	}}
	e := newEnricher(t, src, &clock{now: time.Unix(0, 0)}, newRecorder(), nil)

	if _, err := e.Enrich(ctx, rows("1.1.1.1")); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestEnrichConfigurationMismatches(t *testing.T) {
	e := newEnricher(t, &fakeSource{fn: geo}, &clock{now: time.Unix(0, 0)}, newRecorder(), nil)

	missing := source.ResultSet{Columns: []source.Column{{Name: "other"}}, Rows: []source.Row{{"other": "x"}}}
	if _, err := e.Enrich(context.Background(), missing); err == nil ||
		!strings.Contains(err.Error(), `params_from.ip: result has no field "ip_address"`) {
		t.Errorf("missing key column err = %v", err)
	}

	collide := rows("1.1.1.1")
	collide.Columns = append(collide.Columns, source.Column{Name: "city"})
	if _, err := e.Enrich(context.Background(), collide); err == nil ||
		!strings.Contains(err.Error(), `field "city" collides with a result column`) {
		t.Errorf("collision err = %v", err)
	}
}

func TestDisabledLookupFillsEmptyFields(t *testing.T) {
	rec := newRecorder()
	e := newEnricher(t, nil, &clock{now: time.Unix(0, 0)}, rec, nil)

	rs, err := e.Enrich(context.Background(), rows("1.1.1.1"))
	if err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if rs.Rows[0]["city"] != "" || rs.Rows[0]["latitude"] != "" {
		t.Errorf("fields = %v, want empty", rs.Rows[0])
	}
	if got := rec.get(telemetry.LookupSkipped); got != 1 {
		t.Errorf("skipped = %d, want 1", got)
	}
}

func TestCacheEvictsSoonestExpiringAtCapacity(t *testing.T) {
	src := &fakeSource{fn: geo}
	c := &clock{now: time.Unix(0, 0)}
	e := newEnricher(t, src, c, newRecorder(), func(s *lookup.Spec) { s.MaxEntries = 2 })

	for _, ip := range []string{"a", "b", "c"} {
		c.now = c.now.Add(time.Second)
		if _, err := e.Enrich(context.Background(), rows(ip)); err != nil {
			t.Fatalf("Enrich %s: %v", ip, err)
		}
	}
	if _, err := e.Enrich(context.Background(), rows("b", "c")); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if got := src.callCount(); got != 3 {
		t.Errorf("requests = %d, want b and c still cached (3)", got)
	}
	if _, err := e.Enrich(context.Background(), rows("a")); err != nil {
		t.Fatalf("Enrich: %v", err)
	}
	if got := src.callCount(); got != 4 {
		t.Errorf("requests = %d, want a evicted and refetched (4)", got)
	}
}
