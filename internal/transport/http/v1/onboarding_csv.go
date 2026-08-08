package v1

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/onboarding"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/vehicles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) getOnboardingTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOnboarding) {
		return
	}
	template, ok := onboarding.CSVTemplate(r.PathValue("entity"))
	if !ok {
		httpx.WriteError(w, apperr.Validation("unsupported onboarding entity"))
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, template)
}

func (h *Handler) importOnboardingCSV(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOnboarding) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	entity := r.PathValue("entity")
	var body []byte
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			httpx.WriteError(w, apperr.Validation("invalid multipart CSV"))
			return
		}
		file, _, ferr := r.FormFile("file")
		if ferr != nil {
			httpx.WriteError(w, apperr.Validation("CSV file field required"))
			return
		}
		defer file.Close()
		body, err = io.ReadAll(file)
	} else {
		body, err = io.ReadAll(io.LimitReader(r.Body, 10<<20))
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	rows, rowErrors := onboarding.ParseCSV(entity, bytes.NewReader(body))
	if len(rowErrors) > 0 && len(rows) == 0 {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"created": 0, "skipped": len(rowErrors), "errors": rowErrors})
		return
	}
	created, skipped := 0, len(rowErrors)
	for i, row := range rows {
		line := i + 2
		var createErr error
		switch entity {
		case "vehicles":
			if strings.TrimSpace(row["plate"]) == "" {
				createErr = apperr.Validation("plate is required")
			} else {
				year := 0
				if row["year"] != "" {
					year, createErr = strconv.Atoi(row["year"])
				}
				if createErr == nil {
					_, createErr = h.deps.Vehicles.Create(r.Context(), tid, vehicles.CreateInput{
						FleetID: row["fleetId"], Plate: row["plate"], Model: row["model"], VIN: row["vin"],
						ClassID: row["classId"], GroupID: row["groupId"], DeviceID: row["deviceId"],
						FuelType: row["fuelType"], Year: year, Color: row["color"], Notes: row["notes"],
					})
				}
			}
		case "drivers":
			if h.deps.Catalog == nil {
				createErr = apperr.Unavailable("catalog unavailable")
			} else if strings.TrimSpace(row["name"]) == "" {
				createErr = apperr.Validation("name is required")
			} else {
				_, createErr = h.deps.Catalog.CreateDriver(r.Context(), tid, catalog.Driver{
					Name: row["name"], Status: row["status"], Phone: row["phone"], License: row["license"],
					LicenseClass: row["licenseClass"], LicenseNumber: row["licenseNumber"],
					LicenseExpiry: row["licenseExpiry"], HireDate: row["hireDate"], Notes: row["notes"],
				})
			}
		default:
			httpx.WriteError(w, apperr.Validation("unsupported onboarding entity"))
			return
		}
		if createErr != nil {
			skipped++
			rowErrors = append(rowErrors, onboarding.CSVRowError{Line: line, Message: createErr.Error()})
			continue
		}
		created++
	}
	h.recordAudit(r, tid, "onboarding.import."+entity, entity)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"created": created, "skipped": skipped, "errors": rowErrors})
}
