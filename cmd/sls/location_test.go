package main

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/markdrayton/sls/geo"
	"github.com/markdrayton/sls/googlemaps"
	"github.com/markdrayton/sls/strava"
)

func TestRoundedStartLocations(t *testing.T) {
	start := geo.LatLng{51.5, -0.1}
	got := roundedStartLocations(strava.Activities{
		{Type: "Ride", StartLatLng: start},
		{Type: "Run", StartLatLng: start},
		{Type: "Run"}, // no GPS
		{Type: "VirtualRide", StartLatLng: geo.LatLng{-11.6, 166.9}},
		{Type: "VirtualRun", StartLatLng: geo.LatLng{40.7, -74.0}},
	})
	if len(got) != 1 || got[0] != geo.RoundLatLng(start) {
		t.Errorf("got %v, want only the cell containing %v", got, start)
	}
}

type geocodeStub func(*http.Request) (*http.Response, error)

func (f geocodeStub) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestStartLocationsKeepsProgress(t *testing.T) {
	good, bad := geo.LatLng{51.5, -0.1}, geo.LatLng{45.9, 6.6}
	activities := strava.Activities{{Type: "Ride", StartLatLng: good}, {Type: "Ride", StartLatLng: bad}}
	cache := filepath.Join(t.TempDir(), "locations.json")

	failing := fmt.Sprintf("%f,", geo.RoundLatLng(bad)[0])
	transport := http.DefaultTransport
	defer func() { http.DefaultTransport = transport }()
	http.DefaultTransport = geocodeStub(func(r *http.Request) (*http.Response, error) {
		body := `{"status":"OK","results":[{}]}`
		if strings.HasPrefix(r.URL.Query().Get("latlng"), failing) {
			body = `{"status":"OVER_QUERY_LIMIT"}`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	s := sls{locationCache: cache, gc: googlemaps.NewClient("key")}

	// Repeat because the failure can cancel the other lookup
	var lm LocationMap
	for i := 0; i < 1000 && len(lm) == 0; i++ {
		var err error
		if lm, err = s.startLocations(activities); err == nil {
			t.Fatal("no error for a failed lookup")
		}
	}
	if _, ok := lm[geo.RoundLatLng(good)]; !ok || len(lm) != 1 {
		t.Fatalf("got %v, want only the successful lookup", lm)
	}

	// Refreshing must not discard an entry whose new lookup fails
	s.writeLocationCache(LocationMap{geo.RoundLatLng(bad): {LatLng: geo.RoundLatLng(bad)}})
	s.refreshCache, s.refreshLocations = true, true
	lm, _ = s.startLocations(activities)
	if _, ok := lm[geo.RoundLatLng(bad)]; !ok {
		t.Errorf("got %v, lost the cached entry", lm)
	}
}
