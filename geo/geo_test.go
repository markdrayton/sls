package geo

import (
	"math"
	"testing"
)

func TestRoundLatLng(t *testing.T) {
	const kmPerDegree = 2 * math.Pi * earthRadiusKm / 360

	for _, lat := range []float64{-33.87, -0.001, 0.001, 37.77, 45.86, 51.50, 51.83} {
		for _, lng := range []float64{-122.42, -0.40, 2.00, 151.21} {
			got := RoundLatLng(LatLng{lat, lng})

			// The result is the south-west corner of a cell, so it must be
			// no more than roundKm below the input on each axis.
			dLat := (lat - got[0]) * kmPerDegree
			dLng := (lng - got[1]) * kmPerDegree * math.Cos(deg2rad(got[0]))
			for _, d := range []float64{dLat, dLng} {
				if d < 0 || d >= roundKm {
					t.Errorf("RoundLatLng(%v, %v) = %v: moved %.2f km north, %.2f km east", lat, lng, got, dLat, dLng)
				}
			}
		}
	}
}

func TestCellSize(t *testing.T) {
	const kmPerDegree = 2 * math.Pi * earthRadiusKm / 360

	for _, lat := range []float64{0, 37.77, 51.83, -60} {
		// Count the cells crossed going one degree east
		cells := make(map[LatLng]bool)
		for i := 0; i < 100000; i++ {
			cells[RoundLatLng(LatLng{lat, float64(i) / 100000})] = true
		}
		width := kmPerDegree * math.Cos(deg2rad(lat)) / float64(len(cells))
		if math.Abs(width-roundKm) > 0.1 {
			t.Errorf("latitude %v: cells are %.2f km wide, want %d", lat, width, roundKm)
		}
	}
}
