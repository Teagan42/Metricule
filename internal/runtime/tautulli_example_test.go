package runtime_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/teagan42/metricule/internal/config"
	"github.com/teagan42/metricule/internal/runtime"
)

// Creates the columns of Tautulli's sessions table that the example reads, with one
// remote stream and one LAN stream.
func tautulliDB(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tautulli.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()
	for _, stmt := range []string{
		`CREATE TABLE sessions (
			session_id TEXT, ip_address TEXT, friendly_name TEXT, user TEXT, full_title TEXT,
			product TEXT, platform TEXT, stream_video_resolution TEXT, container TEXT,
			stream_video_full_resolution TEXT, stream_video_decision TEXT,
			transcode_decision TEXT, transcode_hw_decoding INTEGER, transcode_hw_encoding INTEGER,
			media_type TEXT, audio_codec TEXT, stream_audio_codec TEXT, quality_profile TEXT,
			view_offset INTEGER, duration INTEGER, state TEXT, relayed INTEGER, secure INTEGER)`,
		`INSERT INTO sessions VALUES
			('remote', '8.8.8.8', 'Alice', 'alice', 'Andor - Pilot', 'Plex Web', 'osx',
			 '1080', 'mkv', '1080p', 'direct play', 'direct play', 0, 0, 'episode',
			 'eac3', 'eac3', 'Original', 600, 1200, 'playing', 0, 1),
			('lan', '10.0.0.5', 'Bob', 'bob', 'Dune', 'Plex for LG', 'webos',
			 '4k', 'mkv', '4k', 'copy', 'copy', 0, 0, 'movie',
			 'truehd', 'truehd', 'Original', 0, 0, 'paused', 0, 1)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	return path
}

// Answers get_geoip_lookup the way Tautulli does: plex.tv locates a public address,
// and a private one comes back as an error envelope with HTTP 200.
func tautulliAPI(t *testing.T, requests *atomic.Int64) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("X-Api-Key") != "tautulli-key" || r.URL.Query().Get("cmd") != "get_geoip_lookup" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("ip_address") != "8.8.8.8" {
			_, _ = w.Write([]byte(`{"response":{"result":"error","message":"Failed to lookup GeoIP info","data":{}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"response":{"result":"success","message":null,"data":{
			"city":"Mountain View","code":"US","continent":"NA","country":"United States",
			"latitude":37.386,"longitude":-122.0838,"postal_code":"94035","region":"California",
			"timezone":"America/Los_Angeles","accuracy":null}}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func loadTautulli(t *testing.T, apiURL string) *config.Config {
	t.Helper()
	cfg, _, err := config.Load("../../examples/tautulli/metricule.yaml")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	cfg.Sources["tautulli"].SQLite.Path = tautulliDB(t)
	cfg.Sources["tautulli_api"].HTTP.BaseURL = apiURL
	return cfg
}

func TestTautulliExampleGeolocatesStreams(t *testing.T) {
	t.Setenv("TAUTULLI_API_KEY", "tautulli-key")
	var requests atomic.Int64
	cfg := loadTautulli(t, tautulliAPI(t, &requests).URL)

	report, err := runtime.CollectOnce(context.Background(), cfg, "varken_tautulli_hash", nil)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	for _, want := range []string{
		`latitude="37.386"`, `longitude="-122.0838"`, `location="Mountain View"`, `session_id="remote"`,
		`latitude="",location="",longitude="",media_type="Movie"`,
	} {
		if !strings.Contains(report.Exposition, want) {
			t.Errorf("exposition missing %q:\n%s", want, report.Exposition)
		}
	}
	if report.Samples != 2 {
		t.Errorf("samples = %d, want both streams", report.Samples)
	}
	if got := requests.Load(); got != 2 {
		t.Errorf("API requests = %d, want one per distinct address (2)", got)
	}
}

func TestTautulliExampleRunsWithoutAPIKey(t *testing.T) {
	t.Setenv("TAUTULLI_API_KEY", "")
	var requests atomic.Int64
	cfg := loadTautulli(t, tautulliAPI(t, &requests).URL)

	report, err := runtime.CollectOnce(context.Background(), cfg, "varken_tautulli_hash", nil)
	if err != nil {
		t.Fatalf("an unset key must disable the optional lookup, not the metric: %v", err)
	}
	if report.Samples != 2 {
		t.Errorf("samples = %d, want both streams", report.Samples)
	}
	if strings.Contains(report.Exposition, "Mountain View") {
		t.Errorf("geo labels resolved without an API key:\n%s", report.Exposition)
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("API requests = %d, want none while the lookup is disabled", got)
	}
}
