package main

import "math"

// Morocco demo geography — real hubs / A1 & A7 corridor waypoints.
// Site x/y use the same WGS84→0–100 projection as ostoul-web latLngToMap.

const (
	latMinMA = 27.5
	latMaxMA = 36.0
	lngMinMA = -10.0
	lngMaxMA = -1.0
)

// Real place coordinates used across sites, geofences, trips, and job stops.
var (
	placeCasaDC = [2]float64{33.5892, -7.6328} // Ain Sebaa logistics / DC area
	placeCasaCentre = [2]float64{33.5731, -7.5898}
	placeMarjaneCalifornie = [2]float64{33.5550, -7.6400}
	placeSidiMaarouf = [2]float64{33.5400, -7.6400}
	placeRabatAgdal = [2]float64{33.9716, -6.8498}
	placeRabatCentre = [2]float64{34.0209, -6.8416}
	placeKenitra = [2]float64{34.2610, -6.5802}
	placeLarache = [2]float64{35.1930, -6.1560}
	placeAsilah = [2]float64{35.4650, -6.0350}
	placeTangierCity = [2]float64{35.7595, -5.8340}
	placeTangierMed = [2]float64{35.8900, -5.5000} // Port Tanger Med
	placeMohammedia = [2]float64{33.6870, -7.3830}
	placeBouznika = [2]float64{33.7890, -7.1590}
	placeSkhirat = [2]float64{33.8520, -7.0300}
	placeTemara = [2]float64{33.9270, -6.9060}
	placeMarrakech = [2]float64{31.6295, -7.9811}
	placeAgadir = [2]float64{30.4278, -9.5981}
	placeTaroudantA7 = [2]float64{30.5500, -9.2000}
	placeImiNTanout = [2]float64{31.0000, -8.9000}
	placeChichaoua = [2]float64{31.5430, -8.7630}
	placeBenguerir = [2]float64{32.2400, -7.9500}
	placeSettat = [2]float64{33.0010, -7.6160}
)

// A1 Casablanca → Rabat (coastal autoroute).
func routeCasaToRabat() [][2]float64 {
	return [][2]float64{
		placeCasaCentre,
		placeMohammedia,
		placeBouznika,
		placeSkhirat,
		placeTemara,
		placeRabatAgdal,
	}
}

// A1 Rabat → Tangier (north corridor).
func routeRabatToTangier() [][2]float64 {
	return [][2]float64{
		placeRabatAgdal,
		placeKenitra,
		placeLarache,
		placeAsilah,
		placeTangierCity,
	}
}

// A7 Agadir → Marrakech (completed long haul).
func routeAgadirToMarrakech() [][2]float64 {
	return [][2]float64{
		placeAgadir,
		placeTaroudantA7,
		placeImiNTanout,
		placeChichaoua,
		placeMarrakech,
	}
}

// latLngToMapXY matches ostoul-web src/lib/api/mappers.ts latLngToMap.
func latLngToMapXY(lat, lng float64) (x, y float64) {
	x = ((lng - lngMinMA) / (lngMaxMA - lngMinMA)) * 100
	y = ((latMaxMA - lat) / (latMaxMA - latMinMA)) * 100
	return clamp(x, 5, 95), clamp(y, 5, 95)
}

func clamp(v, lo, hi float64) float64 {
	return math.Min(hi, math.Max(lo, v))
}
