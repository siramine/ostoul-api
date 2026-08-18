package simfixture

// Vertical keys for seed/sim separation.
const (
	VerticalDispatch     = "dispatch"
	VerticalColdChain    = "cold_chain"
	VerticalSchool       = "school"
	VerticalWaste        = "waste"
	VerticalConstruction = "construction"
	VerticalFieldService = "field_service"
	VerticalRental       = "rental"
	VerticalCore         = "core"
)

// Dedicated seed vehicles — one vertical must not borrow another's fleet unit.
const (
	VehDispatch        = "seed_veh_1"
	VehColdChilled     = "seed_veh_2"
	VehConstruction    = "seed_veh_3"
	VehFieldService    = "seed_veh_4"
	VehRental          = "seed_veh_5"
	VehChaosOOS        = "seed_veh_6"
	VehWasteB          = "seed_veh_7"
	VehColdFrozen      = "seed_veh_8"
	VehSchoolMorning   = "seed_veh_9"
	VehSchoolAfternoon = "seed_veh_10"
	VehWasteA          = "seed_veh_11"
)

// MinSeedVehicles is the floor for vertical-dedicated demo fleet size.
const MinSeedVehicles = 11

// VehicleVertical maps each seed vehicle to its owning vertical.
var VehicleVertical = map[string]string{
	VehDispatch:        VerticalDispatch,
	VehColdChilled:     VerticalColdChain,
	VehConstruction:    VerticalConstruction,
	VehFieldService:    VerticalFieldService,
	VehRental:          VerticalRental,
	VehChaosOOS:        VerticalCore,
	VehWasteB:          VerticalWaste,
	VehColdFrozen:      VerticalColdChain,
	VehSchoolMorning:   VerticalSchool,
	VehSchoolAfternoon: VerticalSchool,
	VehWasteA:          VerticalWaste,
}

// VerticalOf returns the vertical for a seed vehicle (empty for extras).
func VerticalOf(vehicleID string) string {
	if v, ok := VehicleVertical[vehicleID]; ok {
		return v
	}
	return ""
}

// Hub pools keep background wandering inside each vertical's geography.
var verticalHubPools = map[string][][2]float64{
	VerticalDispatch: {
		PlaceCasaDC, PlaceCasaCentre, PlaceMarjaneCalifornie, PlaceSidiMaarouf, PlaceAnfa,
	},
	VerticalColdChain: {
		PlaceKenitra, PlaceRabatAgdal, PlaceAgadir,
		{PlaceCasaDC[0] - 0.02, PlaceCasaDC[1] - 0.03},
	},
	VerticalSchool: {
		PlaceCasaCentre, PlaceMarjaneCalifornie, PlaceAnfa, PlaceSchoolGate, PlaceSidiMaarouf,
	},
	VerticalWaste: {
		{PlaceCasaDC[0] + 0.008, PlaceCasaDC[1] - 0.006},
		{PlaceCasaCentre[0] - 0.01, PlaceCasaCentre[1] - 0.01},
		PlaceAnfa, PlaceMarjaneCalifornie,
	},
	VerticalConstruction: {
		PlaceTangierMed, PlaceTangierCity, PlaceKenitra, PlaceRabatCentre,
	},
	VerticalFieldService: {
		PlaceRabatCentre, PlaceRabatAgdal, PlaceCasaCentre, PlaceKenitra,
	},
	VerticalRental: {
		PlaceMarrakech, PlaceAgadir, PlaceCasaCentre,
	},
	VerticalCore: {
		PlaceCasaDC, PlaceMarrakech,
	},
}

// moroccoWideHubs is the fallback for unassigned extra vehicles.
var moroccoWideHubs = [][2]float64{
	PlaceCasaCentre, PlaceRabatCentre, PlaceTangierCity, PlaceMarrakech, PlaceAgadir, PlaceKenitra,
}

// HubPoolForVertical returns waypoints for background routing.
func HubPoolForVertical(vertical string) [][2]float64 {
	if pools, ok := verticalHubPools[vertical]; ok && len(pools) > 0 {
		return pools
	}
	return moroccoWideHubs
}
