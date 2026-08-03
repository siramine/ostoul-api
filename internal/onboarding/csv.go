package onboarding

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

var csvHeaders = map[string][]string{
	"vehicles": {"plate", "model", "vin", "fleetId", "classId", "groupId", "deviceId", "fuelType", "year", "color", "notes"},
	"drivers":  {"name", "status", "phone", "license", "licenseClass", "licenseNumber", "licenseExpiry", "hireDate", "notes"},
}

// CSVTemplate returns the supported entity header row.
func CSVTemplate(entity string) (string, bool) {
	headers, ok := csvHeaders[entity]
	if !ok {
		return "", false
	}
	return strings.Join(headers, ",") + "\n", true
}

// CSVRowError identifies a malformed source row. Lines include the header row.
type CSVRowError struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// ParseCSV reads a supported onboarding CSV into header-keyed records.
func ParseCSV(entity string, r io.Reader) ([]map[string]string, []CSVRowError) {
	headers, ok := csvHeaders[entity]
	if !ok {
		return nil, []CSVRowError{{Line: 1, Message: "unsupported entity"}}
	}
	reader := csv.NewReader(r)
	reader.TrimLeadingSpace = true
	first, err := reader.Read()
	if err != nil {
		return nil, []CSVRowError{{Line: 1, Message: "header row required"}}
	}
	if len(first) != len(headers) {
		return nil, []CSVRowError{{Line: 1, Message: "invalid CSV header"}}
	}
	for i, header := range headers {
		if strings.TrimSpace(first[i]) != header {
			return nil, []CSVRowError{{Line: 1, Message: "invalid CSV header"}}
		}
	}
	rows := make([]map[string]string, 0)
	errs := make([]CSVRowError, 0)
	for line := 2; ; line++ {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			errs = append(errs, CSVRowError{Line: line, Message: err.Error()})
			continue
		}
		if len(record) != len(headers) {
			errs = append(errs, CSVRowError{Line: line, Message: fmt.Sprintf("expected %d columns", len(headers))})
			continue
		}
		row := make(map[string]string, len(headers))
		empty := true
		for i, header := range headers {
			row[header] = strings.TrimSpace(record[i])
			empty = empty && row[header] == ""
		}
		if empty {
			continue
		}
		rows = append(rows, row)
	}
	return rows, errs
}
