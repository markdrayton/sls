package googlemaps

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/markdrayton/sls/geo"
	"golang.org/x/sync/errgroup"
)

const (
	geocodeUrl = "https://maps.googleapis.com/maps/api/geocode/json?latlng=%f,%f&key=%s"
	// The geocoding API has a 50 QPS limit in addition to quotas. The average
	// response time is 100ms so a parallelism of 3 should stay under the cap.
	numWorkers = 3
)

type Client struct {
	APIKey string
	hc     *http.Client
}

func NewClient(APIKey string) *Client {
	return &Client{APIKey, &http.Client{}}
}

type GoogleGeocodeResponse struct {
	Results []GoogleGeocodeResult `json:"results"`
	Status  string                `json:"status"`
}

type GoogleGeocodeResult struct {
	AddressComponents []GoogleAddressComponent `json:"address_components"`
}

type GoogleAddressComponent struct {
	LongName  string   `json:"long_name"`
	ShortName string   `json:"short_name"`
	Types     []string `json:"types"`
}

type GeocodeResult struct {
	LatLng  geo.LatLng            `json:"latlng"`
	Results []GoogleGeocodeResult `json:"results"`
}

func (c *Client) GeocodePoints(points []geo.LatLng) ([]GeocodeResult, error) {
	if c.APIKey == "" { // not configured
		return nil, nil
	}

	results := make([]GeocodeResult, len(points))
	found := make([]bool, len(points))
	group, ctx := errgroup.WithContext(context.Background())
	group.SetLimit(numWorkers)
	for i, point := range points {
		group.Go(func() error {
			result, err := c.geocode(ctx, point)
			if err != nil {
				return err
			}
			results[i], found[i] = result, true
			return nil
		})
	}
	err := group.Wait()

	// Return the successful lookups even if others failed
	successful := make([]GeocodeResult, 0, len(points))
	for i, result := range results {
		if found[i] {
			successful = append(successful, result)
		}
	}
	return successful, err
}

func (c *Client) geocode(ctx context.Context, point geo.LatLng) (GeocodeResult, error) {
	var result GeocodeResult
	url := fmt.Sprintf(geocodeUrl, point.Lat(), point.Lng(), c.APIKey)
	slog.Debug("fetching " + url)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return result, err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return result, err
	}

	var g GoogleGeocodeResponse
	if err := json.Unmarshal(body, &g); err != nil {
		return result, err
	}

	if g.Status != "OK" && g.Status != "ZERO_RESULTS" {
		return result, fmt.Errorf("got non-OK from Google Maps API: %s", g.Status)
	}
	// Only the first result is used so don't keep the rest
	if len(g.Results) > 1 {
		g.Results = g.Results[:1]
	}
	// ZERO_RESULTS returns empty results array
	return GeocodeResult{point, g.Results}, nil
}
