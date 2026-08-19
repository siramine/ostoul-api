package postgres

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ostoul/ostoul-api/internal/reports"
)

func TestNextRunAtDaily(t *testing.T) {
	loc, err := time.LoadLocation("Africa/Casablanca")
	if err != nil {
		t.Fatal(err)
	}
	// Monday 10:00 local — next daily at hour 8 is Tuesday 08:00
	from := time.Date(2026, 8, 3, 10, 0, 0, 0, loc)
	got := nextRunAt(reports.CreateScheduleInput{
		Cadence: reports.CadenceDaily, Timezone: "Africa/Casablanca", HourLocal: 8,
	}, from)
	want := time.Date(2026, 8, 4, 8, 0, 0, 0, loc).UTC()
	if !got.Equal(want) {
		t.Fatalf("daily nextRunAt got %v want %v", got, want)
	}
}

func TestNextRunAtWeekly(t *testing.T) {
	loc, err := time.LoadLocation("Africa/Casablanca")
	if err != nil {
		t.Fatal(err)
	}
	// Wednesday — next Monday (dayOfWeek=1) at 8
	from := time.Date(2026, 8, 5, 9, 0, 0, 0, loc) // Wed
	got := nextRunAt(reports.CreateScheduleInput{
		Cadence: reports.CadenceWeekly, Timezone: "Africa/Casablanca", DayOfWeek: 1, HourLocal: 8,
	}, from)
	want := time.Date(2026, 8, 10, 8, 0, 0, 0, loc).UTC() // next Monday
	if !got.Equal(want) {
		t.Fatalf("weekly nextRunAt got %v want %v", got, want)
	}
}

func TestNextRunAtMonthly(t *testing.T) {
	loc, err := time.LoadLocation("Africa/Casablanca")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 8, 19, 9, 0, 0, 0, loc)
	got := nextRunAt(reports.CreateScheduleInput{
		Cadence: reports.CadenceMonthly, Timezone: "Africa/Casablanca", HourLocal: 8,
	}, from)
	want := time.Date(2026, 9, 1, 8, 0, 0, 0, loc).UTC()
	if !got.Equal(want) {
		t.Fatalf("monthly nextRunAt got %v want %v", got, want)
	}
}

func TestNormalizeScheduleRecipients(t *testing.T) {
	in := normalizeSchedule(reports.CreateScheduleInput{
		Cadence:    reports.CadenceDaily,
		IncludePDF: true,
		Recipients: reports.RecipientList{
			{Email: " ops@example.com "},
			{Email: "mgr@example.com", Locale: "FR"},
			{Email: "cfo@example.com", Locale: "de", IncludePDF: false},
			{Email: ""},
			{Email: "skip@example.com", Locale: "bad"},
		},
	})
	if in.Name != "Executive daily report" {
		t.Fatalf("default name %q", in.Name)
	}
	if in.Cadence != reports.CadenceDaily {
		t.Fatalf("cadence %q", in.Cadence)
	}
	if len(in.Recipients) != 4 {
		t.Fatalf("recipients len %d: %+v", len(in.Recipients), in.Recipients)
	}
	if in.Recipients[0].Email != "ops@example.com" || !in.Recipients[0].IncludePDF || in.Recipients[0].Locale != "" {
		t.Fatalf("bare email %+v", in.Recipients[0])
	}
	if in.Recipients[1].Locale != "fr" {
		t.Fatalf("locale override %+v", in.Recipients[1])
	}
	if in.Recipients[2].Locale != "" || !in.Recipients[2].IncludePDF {
		// bad locale cleared; includePdf defaults from schedule when false
		t.Fatalf("bad locale / pdf default %+v", in.Recipients[2])
	}
}

func TestNormalizeMaintenanceMonthlySchedule(t *testing.T) {
	in := normalizeSchedule(reports.CreateScheduleInput{
		Template: reports.TemplateMaintenanceMonth,
		Cadence:  reports.CadenceWeekly,
	})
	if in.Template != reports.TemplateMaintenanceMonth {
		t.Fatalf("template %q", in.Template)
	}
	if in.Cadence != reports.CadenceMonthly {
		t.Fatalf("cadence %q", in.Cadence)
	}
	if in.Name != "Maintenance costs (monthly)" {
		t.Fatalf("name %q", in.Name)
	}
}

func TestParseRecipientsJSONLegacyAndObjects(t *testing.T) {
	legacy := reports.ParseRecipientsJSON([]byte(`["a@x.com"," b@x.com "]`))
	if len(legacy) != 2 || legacy[0].Email != "a@x.com" || legacy[1].Email != "b@x.com" {
		t.Fatalf("legacy %+v", legacy)
	}
	objs := reports.ParseRecipientsJSON([]byte(`[
		{"email":"ops@x.com","locale":"fr","includePdf":true},
		"plain@x.com"
	]`))
	if len(objs) != 2 {
		t.Fatalf("mixed len %d", len(objs))
	}
	if objs[0].Email != "ops@x.com" || objs[0].Locale != "fr" || !objs[0].IncludePDF {
		t.Fatalf("object %+v", objs[0])
	}
	if objs[1].Email != "plain@x.com" {
		t.Fatalf("string elem %+v", objs[1])
	}
}

func TestRecipientListUnmarshalCreateInput(t *testing.T) {
	var in reports.CreateScheduleInput
	raw := `{"name":"Ops","cadence":"daily","recipients":["a@x.com",{"email":"b@x.com","locale":"fr"}]}`
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	if len(in.Recipients) != 2 {
		t.Fatalf("%+v", in.Recipients)
	}
}

func TestEffectiveLocaleAndFrenchRender(t *testing.T) {
	r := reports.Recipient{Email: "x@y.com", Locale: "fr"}
	if got := r.EffectiveLocale("en"); got != "fr" {
		t.Fatalf("got %q", got)
	}
	bare := reports.Recipient{Email: "x@y.com"}
	if got := bare.EffectiveLocale("fr"); got != "fr" {
		t.Fatalf("inherit got %q", got)
	}
	_, body := renderExecutive("fr", reports.Snapshot{
		TenantName:    "Demo",
		ActionSummary: []string{"2 vehicles are stale or offline"},
	})
	if !strings.Contains(body, "Rapport") && !strings.Contains(body, "Période") {
		t.Fatalf("expected French body: %s", body)
	}
	if !strings.Contains(body, "véhicules sont périmés ou hors ligne") {
		t.Fatalf("French action missing: %s", body)
	}
}
