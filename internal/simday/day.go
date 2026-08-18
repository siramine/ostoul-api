package simday

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/simday/telemetry"
	"github.com/ostoul/ostoul-api/internal/simfixture"
)

// Actors holds logged-in HTTP clients.
type Actors struct {
	Dispatcher *Client
	Driver1    *Client // Youssef / seed_drv_1
	Driver2    *Client // Salma / seed_drv_2
	Admin      *Client
}

// Day is the simday runtime context shared by packs.
type Day struct {
	Log     *slog.Logger
	API     string
	Actors  Actors
	Tel     *telemetry.Engine
	Packs   map[string]bool
	Started time.Time
}

func (d *Day) has(pack string) bool {
	if len(d.Packs) == 0 {
		return true
	}
	return d.Packs[pack]
}

// ParsePacks parses OSTOUL_SIMDAY_PACKS=dispatch,waste,cold,school,chaos
func ParsePacks(s string) map[string]bool {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || s == "all" {
		return nil // all
	}
	out := map[string]bool{}
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out[p] = true
		}
	}
	return out
}

// RunPacks executes enabled packs sequentially (telemetry already running).
func (d *Day) RunPacks(ctx context.Context) error {
	order := []struct {
		name string
		fn   func(context.Context) error
	}{
		{"chaos", d.packChaos}, // early — assign 409 before other packs use veh6
		{"dispatch", d.packDispatch},
		{"waste", d.packWaste},
		{"cold", d.packCold},
		{"school", d.packSchool},
	}
	for _, p := range order {
		if !d.has(p.name) {
			d.Log.Info("pack skipped", "pack", p.name)
			continue
		}
		d.Log.Info("pack start", "pack", p.name)
		if err := p.fn(ctx); err != nil {
			d.Log.Error("pack failed", "pack", p.name, "err", err)
			// Continue other packs so UI still has activity.
			continue
		}
		d.Log.Info("pack done", "pack", p.name)
	}
	return nil
}

// Places re-exported for packs.
var (
	PlaceCasaDC     = simfixture.PlaceCasaDC
	PlaceCalifornie = simfixture.PlaceMarjaneCalifornie
	PlaceSidi       = simfixture.PlaceSidiMaarouf
	PlaceRabat      = simfixture.PlaceRabatAgdal
	PlaceKenitra    = simfixture.PlaceKenitra
	PlaceAnfa       = simfixture.PlaceAnfa
	PlaceSchool     = simfixture.PlaceSchoolGate
	PlaceCasaCentre = simfixture.PlaceCasaCentre
)
