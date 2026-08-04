package fuelanalytics

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// DefaultMoroccoColumnMap is the identity map for the Ostoul Morocco template.
var DefaultMoroccoColumnMap = map[string]string{
	"date":       FieldDate,
	"plate":      FieldPlate,
	"liters":     FieldLiters,
	"costMad":    FieldCostMad,
	"odometer":   FieldOdometer,
	"station":    FieldStation,
	"cardNumber": FieldCardNumber,
}

// TemplateHeaders is the canonical Morocco fuel-card CSV header row.
var TemplateHeaders = []string{
	FieldDate, FieldPlate, FieldLiters, FieldCostMad, FieldOdometer, FieldStation, FieldCardNumber,
}

// CanonicalFields lists allowed column_map values.
var CanonicalFields = map[string]bool{
	FieldDate: true, FieldPlate: true, FieldLiters: true, FieldCostMad: true,
	FieldOdometer: true, FieldStation: true, FieldCardNumber: true, FieldNotes: true,
}

// CSVTemplate returns the Morocco fuel-card CSV template (header + example row).
func CSVTemplate() string {
	var b strings.Builder
	b.WriteString(strings.Join(TemplateHeaders, ","))
	b.WriteByte('\n')
	b.WriteString("2026-08-01,12345-A-6,45.5,520.00,125430,Afriquia Casa,CARD-001\n")
	return b.String()
}

// ParsedRow is one validated CSV data row keyed by canonical fields.
type ParsedRow struct {
	Line     int
	Fields   map[string]string
	LoggedAt time.Time
	Liters   float64
	CostMad  float64
	Odometer float64
	Plate    string
	Notes    string
}

// ParseFuelCSV reads a fuel-card CSV using column_map (CSV header → canonical field).
// Lines include the header row (data starts at line 2).
func ParseFuelCSV(r io.Reader, columnMap map[string]string) ([]ParsedRow, []ImportRowError) {
	if len(columnMap) == 0 {
		columnMap = DefaultMoroccoColumnMap
	}
	reader := csv.NewReader(r)
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, []ImportRowError{{Line: 1, Message: "header row required"}}
	}
	// Build index: canonical field → column index
	fieldIndex := map[string]int{}
	for i, h := range header {
		h = strings.TrimSpace(h)
		canon, ok := columnMap[h]
		if !ok {
			// try case-insensitive header match
			for k, v := range columnMap {
				if strings.EqualFold(strings.TrimSpace(k), h) {
					canon, ok = v, true
					break
				}
			}
		}
		if !ok || !CanonicalFields[canon] {
			continue
		}
		if _, exists := fieldIndex[canon]; !exists {
			fieldIndex[canon] = i
		}
	}
	if _, ok := fieldIndex[FieldPlate]; !ok {
		return nil, []ImportRowError{{Line: 1, Message: "column map must include plate"}}
	}
	if _, ok := fieldIndex[FieldLiters]; !ok {
		return nil, []ImportRowError{{Line: 1, Message: "column map must include liters"}}
	}
	if _, ok := fieldIndex[FieldCostMad]; !ok {
		return nil, []ImportRowError{{Line: 1, Message: "column map must include costMad"}}
	}

	rows := make([]ParsedRow, 0)
	errs := make([]ImportRowError, 0)
	for line := 2; ; line++ {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			errs = append(errs, ImportRowError{Line: line, Message: err.Error()})
			continue
		}
		get := func(field string) string {
			idx, ok := fieldIndex[field]
			if !ok || idx >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[idx])
		}
		empty := true
		for _, f := range []string{FieldDate, FieldPlate, FieldLiters, FieldCostMad, FieldOdometer, FieldStation, FieldCardNumber, FieldNotes} {
			if get(f) != "" {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		pr := ParsedRow{Line: line, Fields: map[string]string{}}
		for f := range CanonicalFields {
			if v := get(f); v != "" {
				pr.Fields[f] = v
			}
		}
		pr.Plate = NormalizePlate(get(FieldPlate))
		if pr.Plate == "" {
			errs = append(errs, ImportRowError{Line: line, Message: "plate is required"})
			continue
		}
		liters, err := parseNumber(get(FieldLiters))
		if err != nil || liters <= 0 {
			errs = append(errs, ImportRowError{Line: line, Message: "liters must be a positive number"})
			continue
		}
		pr.Liters = liters
		cost, err := parseNumber(get(FieldCostMad))
		if err != nil || cost < 0 {
			errs = append(errs, ImportRowError{Line: line, Message: "costMad must be a non-negative number"})
			continue
		}
		pr.CostMad = cost
		if od := get(FieldOdometer); od != "" {
			odo, err := parseNumber(od)
			if err != nil {
				errs = append(errs, ImportRowError{Line: line, Message: "odometer must be a number"})
				continue
			}
			pr.Odometer = odo
		}
		if ds := get(FieldDate); ds != "" {
			t, err := parseFuelDate(ds)
			if err != nil {
				errs = append(errs, ImportRowError{Line: line, Message: "invalid date (use YYYY-MM-DD or DD/MM/YYYY)"})
				continue
			}
			pr.LoggedAt = t
		}
		pr.Notes = buildNotes(get(FieldStation), get(FieldCardNumber), get(FieldNotes))
		rows = append(rows, pr)
	}
	return rows, errs
}

// NormalizePlate trims and uppercases plate for lookup.
func NormalizePlate(plate string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(plate) {
		if unicode.IsSpace(r) {
			continue
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	return b.String()
}

// ValidateColumnMap ensures values are canonical fields and required keys exist.
func ValidateColumnMap(m map[string]string) error {
	if len(m) == 0 {
		return fmt.Errorf("columnMap is required")
	}
	seen := map[string]bool{}
	for header, field := range m {
		if strings.TrimSpace(header) == "" {
			return fmt.Errorf("empty CSV header in columnMap")
		}
		field = strings.TrimSpace(field)
		if !CanonicalFields[field] {
			return fmt.Errorf("unknown canonical field %q", field)
		}
		seen[field] = true
	}
	for _, req := range []string{FieldPlate, FieldLiters, FieldCostMad} {
		if !seen[req] {
			return fmt.Errorf("columnMap must map a column to %s", req)
		}
	}
	return nil
}

func parseNumber(s string) (float64, error) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, ",", ".")
	return strconv.ParseFloat(s, 64)
}

func parseFuelDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	layouts := []string{
		time.RFC3339,
		"2006-01-02",
		"2006-01-02 15:04:05",
		"02/01/2006",
		"02/01/2006 15:04",
		"02-01-2006",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date")
}

func buildNotes(station, card, notes string) string {
	parts := make([]string, 0, 3)
	if station != "" {
		parts = append(parts, "station:"+station)
	}
	if card != "" {
		parts = append(parts, "card:"+card)
	}
	if notes != "" {
		parts = append(parts, notes)
	}
	return strings.Join(parts, "; ")
}
