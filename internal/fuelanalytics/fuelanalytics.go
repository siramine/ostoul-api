package fuelanalytics

import (
	"context"
	"time"
)

// Summary is fleet fuel efficiency for a period.
type Summary struct {
	PeriodStart    time.Time    `json:"periodStart"`
	PeriodEnd      time.Time    `json:"periodEnd"`
	Liters         float64      `json:"liters"`
	CostMAD        float64      `json:"costMad"`
	DistanceKm     float64      `json:"distanceKm"`
	LitersPer100Km float64      `json:"litersPer100Km"`
	CostPerKm      float64      `json:"costPerKm"`
	VehicleCount   int          `json:"vehicleCount"`
	DataQuality    string       `json:"dataQuality,omitempty"`
	Daily          []DailyPoint `json:"daily"`
}

// DailyPoint is one UTC calendar day in the requested fuel analytics range.
type DailyPoint struct {
	Day        time.Time `json:"day"`
	Liters     float64   `json:"liters"`
	DistanceKm float64   `json:"distanceKm"`
	CostMAD    float64   `json:"costMad"`
	LPer100    float64   `json:"lPer100"`
}

// VehicleRow is per-vehicle efficiency.
type VehicleRow struct {
	VehicleID      string  `json:"vehicleId"`
	Plate          string  `json:"plate"`
	Liters         float64 `json:"liters"`
	CostMAD        float64 `json:"costMad"`
	DistanceKm     float64 `json:"distanceKm"`
	LitersPer100Km float64 `json:"litersPer100Km"`
	CostPerKm      float64 `json:"costPerKm"`
}

// Service computes fuel efficiency from logs + distance.
type Service interface {
	Summary(ctx context.Context, tenantID string, from, to time.Time) (Summary, error)
	ByVehicle(ctx context.Context, tenantID string, from, to time.Time) ([]VehicleRow, error)
}
