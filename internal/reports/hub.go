package reports

import (
	"time"

	"github.com/ostoul/ostoul-api/internal/billing"
)

const HubSummarySourceExecutive = "executive_snapshot"

// HubTemplateKind classifies a catalog entry.
type HubTemplateKind string

const (
	HubKindScheduled HubTemplateKind = "scheduled"
	HubKindOnDemand  HubTemplateKind = "on_demand"
	HubKindVertical  HubTemplateKind = "vertical"
)

// HubTemplate is one discoverable report in the analytics hub.
type HubTemplate struct {
	ID             string          `json:"id"`
	Kind           HubTemplateKind `json:"kind"`
	TitleKey       string          `json:"titleKey"`
	DescriptionKey string          `json:"descriptionKey,omitempty"`
	Entitlement    string          `json:"entitlement,omitempty"`
	Entitled       bool            `json:"entitled"`
	Cadences       []string        `json:"cadences,omitempty"`
	Formats        []string        `json:"formats,omitempty"`
	Path           string          `json:"path"`
}

// HubCatalog lists report templates available to the tenant.
type HubCatalog struct {
	Templates []HubTemplate `json:"templates"`
}

// HubSummaryOpts configures optional sections in HubSummary.
type HubSummaryOpts struct {
	IncludeFuelAnomalies bool
	IncludeMaintenance   bool
}

// HubSummary is a cross-domain executive rollup for one period.
type HubSummary struct {
	PeriodStart  time.Time            `json:"periodStart"`
	PeriodEnd    time.Time            `json:"periodEnd"`
	Currency     string               `json:"currency"`
	Source       string               `json:"source"`
	Operations   HubOperationsSummary `json:"operations"`
	Fuel         HubFuelSummary       `json:"fuel"`
	Maintenance  *HubMaintenanceSummary `json:"maintenance,omitempty"`
	Reliability  *HubReliabilitySummary `json:"reliability,omitempty"`
	TotalCostMad float64              `json:"totalCostMad"`
}

// HubOperationsSummary covers fleet ops KPIs shared with executive reports.
type HubOperationsSummary struct {
	DistanceKm     float64 `json:"distanceKm"`
	CompletedJobs  int     `json:"completedJobs"`
	LateJobs       int     `json:"lateJobs"`
	OpenAlerts     int     `json:"openAlerts"`
	MaintenanceDue int     `json:"maintenanceDue"`
	ActiveVehicles int     `json:"activeVehicles"`
	StaleOrOffline int     `json:"staleOrOffline"`
}

// HubFuelSummary covers fuel spend and idle attribution for the period.
type HubFuelSummary struct {
	Liters          float64 `json:"liters"`
	CostMad         float64 `json:"costMad"`
	IdleLiters      float64 `json:"idleLiters"`
	IdleCostMad     float64 `json:"idleCostMad"`
	IdleHours       float64 `json:"idleHours"`
	Anomalies       int     `json:"anomalies,omitempty"`
	IdleDataQuality string  `json:"idleDataQuality,omitempty"`
}

// HubMaintenanceSummary is completed WO cost for the period.
type HubMaintenanceSummary struct {
	PartsMad       float64 `json:"partsMad"`
	LabourMad      float64 `json:"labourMad"`
	TotalMad       float64 `json:"totalMad"`
	WorkOrderCount int     `json:"workOrderCount"`
}

// HubReliabilitySummary is fleet health counts (optional section).
type HubReliabilitySummary struct {
	TotalVehicles      int `json:"totalVehicles"`
	StaleOrOffline     int `json:"staleOrOffline"`
	OpenSupportTickets int `json:"openSupportTickets,omitempty"`
}

type hubTemplateDef struct {
	id             string
	kind           HubTemplateKind
	titleKey       string
	descriptionKey string
	entitlement    string
	cadences       []string
	formats        []string
	path           string
}

var hubTemplateDefs = []hubTemplateDef{
	{
		id: TemplateExecutive, kind: HubKindScheduled,
		titleKey: "reports.hub.templates.executive", descriptionKey: "reports.hub.templates.executiveDesc",
		entitlement: billing.EntitlementScheduledReports,
		cadences:    []string{CadenceDaily, CadenceWeekly},
		formats:     []string{"html"},
		path:        "/api/v1/report-schedules/preview",
	},
	{
		id: TemplateMaintenanceMonth, kind: HubKindScheduled,
		titleKey: "reports.hub.templates.maintenanceMonthly", descriptionKey: "reports.hub.templates.maintenanceMonthlyDesc",
		entitlement: billing.EntitlementScheduledReports,
		cadences:    []string{CadenceMonthly},
		formats:     []string{"html"},
		path:        "/api/v1/report-schedules/preview",
	},
	{
		id: "fuel_efficiency", kind: HubKindOnDemand,
		titleKey: "reports.hub.templates.fuelEfficiency", descriptionKey: "reports.hub.templates.fuelEfficiencyDesc",
		entitlement: billing.EntitlementFuelAnalytics,
		formats:     []string{"json"},
		path:        "/api/v1/fuel/analytics/summary",
	},
	{
		id: "fuel_reconciliation", kind: HubKindOnDemand,
		titleKey: "reports.hub.templates.fuelReconciliation", descriptionKey: "reports.hub.templates.fuelReconciliationDesc",
		entitlement: billing.EntitlementFuelAnalytics,
		formats:     []string{"json"},
		path:        "/api/v1/fuel/reconciliation/summary",
	},
	{
		id: "maintenance_costs", kind: HubKindOnDemand,
		titleKey: "reports.hub.templates.maintenanceCosts", descriptionKey: "reports.hub.templates.maintenanceCostsDesc",
		entitlement: billing.EntitlementAnalytics,
		formats:     []string{"json"},
		path:        "/api/v1/analytics/maintenance-costs",
	},
	{
		id: "overview_stats", kind: HubKindOnDemand,
		titleKey: "reports.hub.templates.overview", descriptionKey: "reports.hub.templates.overviewDesc",
		entitlement: billing.EntitlementAnalytics,
		formats:     []string{"json"},
		path:        "/api/v1/overview/stats",
	},
	{
		id: "driver_safety", kind: HubKindOnDemand,
		titleKey: "reports.hub.templates.driverSafety", descriptionKey: "reports.hub.templates.driverSafetyDesc",
		entitlement: billing.EntitlementDriverSafety,
		formats:     []string{"json"},
		path:        "/api/v1/safety/summary",
	},
	{
		id: "rental_utilization", kind: HubKindVertical,
		titleKey: "reports.hub.templates.rentalUtilization", descriptionKey: "reports.hub.templates.rentalUtilizationDesc",
		entitlement: billing.EntitlementRental,
		formats:     []string{"json", "csv"},
		path:        "/api/v1/rental/reports/utilization",
	},
	{
		id: "school_attendance", kind: HubKindVertical,
		titleKey: "reports.hub.templates.schoolAttendance", descriptionKey: "reports.hub.templates.schoolAttendanceDesc",
		entitlement: billing.EntitlementSchoolTransport,
		formats:     []string{"json", "csv"},
		path:        "/api/v1/school/reports/attendance",
	},
	{
		id: "school_on_time", kind: HubKindVertical,
		titleKey: "reports.hub.templates.schoolOnTime", descriptionKey: "reports.hub.templates.schoolOnTimeDesc",
		entitlement: billing.EntitlementSchoolTransport,
		formats:     []string{"json", "csv"},
		path:        "/api/v1/school/reports/on-time",
	},
	{
		id: "cold_chain_compliance", kind: HubKindVertical,
		titleKey: "reports.hub.templates.coldChainCompliance", descriptionKey: "reports.hub.templates.coldChainComplianceDesc",
		entitlement: billing.EntitlementColdChain,
		formats:     []string{"json", "csv"},
		path:        "/api/v1/cold-chain/reports/compliance",
	},
	{
		id: "construction_utilization", kind: HubKindVertical,
		titleKey: "reports.hub.templates.constructionUtilization", descriptionKey: "reports.hub.templates.constructionUtilizationDesc",
		entitlement: billing.EntitlementConstruction,
		formats:     []string{"json"},
		path:        "/api/v1/construction/reports/utilization",
	},
	{
		id: "waste_completion", kind: HubKindVertical,
		titleKey: "reports.hub.templates.wasteCompletion", descriptionKey: "reports.hub.templates.wasteCompletionDesc",
		entitlement: billing.EntitlementWaste,
		formats:     []string{"json", "csv", "pdf"},
		path:        "/api/v1/waste/reports/completion",
	},
	{
		id: "field_service_sla", kind: HubKindVertical,
		titleKey: "reports.hub.templates.fieldServiceSLA", descriptionKey: "reports.hub.templates.fieldServiceSLADesc",
		entitlement: billing.EntitlementFieldService,
		formats:     []string{"json"},
		path:        "/api/v1/field-service/reports/sla",
	},
}

// BuildCatalog returns the static report library with entitlement flags applied.
func BuildCatalog(hasEntitlement func(flag string) bool) HubCatalog {
	out := HubCatalog{Templates: make([]HubTemplate, 0, len(hubTemplateDefs))}
	for _, def := range hubTemplateDefs {
		entitled := def.entitlement == "" || hasEntitlement(def.entitlement)
		out.Templates = append(out.Templates, HubTemplate{
			ID:             def.id,
			Kind:           def.kind,
			TitleKey:       def.titleKey,
			DescriptionKey: def.descriptionKey,
			Entitlement:    def.entitlement,
			Entitled:       entitled,
			Cadences:       def.cadences,
			Formats:        def.formats,
			Path:           def.path,
		})
	}
	return out
}

// SummaryFromSnapshot maps an executive snapshot into a hub summary payload.
func SummaryFromSnapshot(snap Snapshot, currency string, opts HubSummaryOpts, maint *HubMaintenanceSummary) HubSummary {
	out := HubSummary{
		PeriodStart: snap.PeriodStart,
		PeriodEnd:   snap.PeriodEnd,
		Currency:    currency,
		Source:      HubSummarySourceExecutive,
		Operations: HubOperationsSummary{
			DistanceKm:     snap.DistanceKm,
			CompletedJobs:  snap.CompletedJobs,
			LateJobs:       snap.LateJobs,
			OpenAlerts:     snap.OpenAlerts,
			MaintenanceDue: snap.MaintenanceDue,
			ActiveVehicles: snap.ActiveVehicles,
			StaleOrOffline: snap.StaleOrOffline,
		},
		Fuel: HubFuelSummary{
			Liters:          snap.FuelLiters,
			CostMad:         snap.FuelCostMAD,
			IdleLiters:      snap.IdleLiters,
			IdleCostMad:     snap.IdleCostMAD,
			IdleHours:       snap.IdleHours,
			IdleDataQuality: "duration_estimate",
		},
	}
	if opts.IncludeFuelAnomalies {
		out.Fuel.Anomalies = snap.FuelAnomalies
	}
	if maint != nil {
		out.Maintenance = maint
	}
	out.TotalCostMad = out.Fuel.CostMad
	if out.Maintenance != nil {
		out.TotalCostMad += out.Maintenance.TotalMad
	}
	return out
}
