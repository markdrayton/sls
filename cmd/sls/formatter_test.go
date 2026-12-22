package main

import (
	"testing"

	"github.com/markdrayton/sls/strava"
)

func TestFormatPace(t *testing.T) {
	tests := []struct {
		activity strava.Activity
		want     string
	}{
		{strava.Activity{Type: "Run", Distance: 10000, MovingTime: 3000}, "5:00"},
		{strava.Activity{Type: "VirtualRun", Distance: 5000, MovingTime: 1627}, "5:25"},
		{strava.Activity{Type: "Run", Distance: 1000, MovingTime: 605}, "10:05"},
		{strava.Activity{Type: "Run", Distance: 2000, MovingTime: 599}, "5:00"},
		{strava.Activity{Type: "Run", MovingTime: 600}, "-"},
		{strava.Activity{Type: "Ride", Distance: 10000, MovingTime: 1200}, "-"},
	}
	for _, tt := range tests {
		got := formatPace(nil, CompositeActivity{A: tt.activity})
		if got != tt.want {
			t.Errorf("formatPace(%+v) = %q, want %q", tt.activity, got, tt.want)
		}
	}
}
