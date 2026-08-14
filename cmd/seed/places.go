package main

// Morocco demo geography — real hubs for sites, geofences, jobs, and vehicle start points.
// Site x/y use the same WGS84→0–100 projection as ostoul-web latLngToMap.

const (
	latMinMA = 27.5
	latMaxMA = 36.0
	lngMinMA = -10.0
	lngMaxMA = -1.0
)

// Real place coordinates used across sites, geofences, and job stops.
var (
	placeCasaDC            = [2]float64{33.5892, -7.6328} // Ain Sebaa logistics / DC area
	placeCasaCentre        = [2]float64{33.5731, -7.5898}
	placeMarjaneCalifornie = [2]float64{33.5550, -7.6400}
	placeSidiMaarouf       = [2]float64{33.5400, -7.6400}
	placeRabatAgdal        = [2]float64{33.9716, -6.8498}
	placeRabatCentre       = [2]float64{34.0209, -6.8416}
	placeKenitra           = [2]float64{34.2610, -6.5802}
	placeTangierCity       = [2]float64{35.7595, -5.8340}
	placeTangierMed        = [2]float64{35.8900, -5.5000} // Port Tanger Med
	placeMarrakech         = [2]float64{31.6295, -7.9811}
	placeAgadir            = [2]float64{30.4278, -9.5981}
)

// latLngToMapXY matches ostoul-web src/lib/api/mappers.ts latLngToMap.
func latLngToMapXY(lat, lng float64) (x, y float64) {
	x = ((lng - lngMinMA) / (lngMaxMA - lngMinMA)) * 100
	y = ((latMaxMA - lat) / (latMaxMA - latMinMA)) * 100
	return clamp(x, 5, 95), clamp(y, 5, 95)
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
