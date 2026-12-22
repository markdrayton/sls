package main

import (
	"testing"

	"github.com/markdrayton/sls/geo"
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
