package googlemaps

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/markdrayton/sls/geo"
)

type stubTransport string

func (body stubTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
}

func TestGeocodePointsKeepsFirstResult(t *testing.T) {
	body := `{"status":"OK","results":[{"address_components":[{"short_name":"first"}]},{"address_components":[]}]}`
	c := &Client{"key", &http.Client{Transport: stubTransport(body)}}

	// Two points because a single result can be lost by GeocodePoints
	results, err := c.GeocodePoints([]geo.LatLng{{1, 1}, {2, 2}})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if len(r.Results) != 1 || r.Results[0].AddressComponents[0].ShortName != "first" {
			t.Errorf("got %+v, want only the first result", r.Results)
		}
	}
}
