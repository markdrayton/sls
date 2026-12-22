package geo

import (
	"math"
)

const (
	earthRadiusKm = 6378
	roundKm       = 2
)

type LatLng [2]float64

func (l *LatLng) Lat() float64 {
	return l[0]
}

func (l *LatLng) Lng() float64 {
	return l[1]
}

func (l *LatLng) IsZero() bool {
	return l.Lat() == 0 && l.Lng() == 0
}

// RoundLatLng returns the centre of the cell, roughly roundKm square, that
// contains l
func RoundLatLng(l LatLng) LatLng {
	lat := cellCentre(l.Lat(), earthRadiusKm, roundKm)
	// radius of the circle of latitude
	latRadius := earthRadiusKm * math.Cos(deg2rad(lat))
	lng := cellCentre(l.Lng(), latRadius, roundKm)
	return LatLng{lat, lng}
}

func deg2rad(degrees float64) float64 {
	return degrees * (math.Pi / 180)
}

func rad2deg(radians float64) float64 {
	return radians * (180 / math.Pi)
}

// cellCentre divides a circle into arcs of length step and returns the angle at
// the middle of the one containing degrees
func cellCentre(degrees, radius, step float64) float64 {
	arc := radius * deg2rad(degrees)
	return rad2deg((math.Floor(arc/step) + 0.5) * step / radius)
}
