package googlemaps

import (
	"io/ioutil"
	"net/http"
	"strings"
	"testing"

	"github.com/markdrayton/sls/geo"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGeocodePointsReturnsEveryResult(t *testing.T) {
	c := &Client{"key", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: ioutil.NopCloser(strings.NewReader(`{"status":"OK"}`))}, nil
	})}}
	points := []geo.LatLng{{1, 1}, {2, 2}, {3, 3}}

	for i := 0; i < 1000; i++ {
		results, err := c.GeocodePoints(points)
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != len(points) {
			t.Fatalf("run %d: got %d results, want %d", i, len(results), len(points))
		}
	}
}
