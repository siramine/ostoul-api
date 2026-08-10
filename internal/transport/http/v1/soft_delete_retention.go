package v1

import (
	"net/http"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/retention"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireDataGovernance(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementDataGovernance)
}

func (h *Handler) wantIncludeDeleted(w http.ResponseWriter, r *http.Request) bool {
	if !queryTruthy(r.URL.Query().Get("includeDeleted")) {
		return false
	}
	p, ok := auth.FromContext(r.Context())
	if !ok || !auth.HasPermission(p.Roles, auth.PermAdmin) {
		httpx.WriteError(w, apperr.Forbidden("includeDeleted requires Admin"))
		return false
	}
	if !h.requireDataGovernance(w, r) {
		return false
	}
	return true
}

func queryTruthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func (h *Handler) softDeleteEntity(w http.ResponseWriter, r *http.Request, action string, run func(tid, id string) error) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	id := r.PathValue("id")
	if err := run(tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, action, id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) restoreEntity(w http.ResponseWriter, r *http.Request, action string, run func(tid, id string) error) {
	if !h.requireDataGovernance(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	id := r.PathValue("id")
	if err := run(tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, action, id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deleteVehicle(w http.ResponseWriter, r *http.Request) {
	if h.deps.Vehicles == nil {
		httpx.WriteError(w, apperr.Unavailable("vehicles"))
		return
	}
	h.softDeleteEntity(w, r, "vehicle.delete", func(tid, id string) error {
		return h.deps.Vehicles.SoftDelete(r.Context(), tid, id)
	})
}

func (h *Handler) restoreVehicle(w http.ResponseWriter, r *http.Request) {
	if h.deps.Vehicles == nil {
		httpx.WriteError(w, apperr.Unavailable("vehicles"))
		return
	}
	h.restoreEntity(w, r, "vehicle.restore", func(tid, id string) error {
		return h.deps.Vehicles.Restore(r.Context(), tid, id)
	})
}

func (h *Handler) deleteDriver(w http.ResponseWriter, r *http.Request) {
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Unavailable("catalog"))
		return
	}
	h.softDeleteEntity(w, r, "driver.delete", func(tid, id string) error {
		return h.deps.Catalog.SoftDeleteDriver(r.Context(), tid, id)
	})
}

func (h *Handler) restoreDriver(w http.ResponseWriter, r *http.Request) {
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Unavailable("catalog"))
		return
	}
	h.restoreEntity(w, r, "driver.restore", func(tid, id string) error {
		return h.deps.Catalog.RestoreDriver(r.Context(), tid, id)
	})
}

func (h *Handler) deleteFleet(w http.ResponseWriter, r *http.Request) {
	if h.deps.Fleets == nil {
		httpx.WriteError(w, apperr.Unavailable("fleets"))
		return
	}
	h.softDeleteEntity(w, r, "fleet.delete", func(tid, id string) error {
		return h.deps.Fleets.Delete(r.Context(), tid, id)
	})
}

func (h *Handler) restoreFleet(w http.ResponseWriter, r *http.Request) {
	if h.deps.Fleets == nil {
		httpx.WriteError(w, apperr.Unavailable("fleets"))
		return
	}
	h.restoreEntity(w, r, "fleet.restore", func(tid, id string) error {
		return h.deps.Fleets.Restore(r.Context(), tid, id)
	})
}

func (h *Handler) deleteDevice(w http.ResponseWriter, r *http.Request) {
	if h.deps.Devices == nil {
		httpx.WriteError(w, apperr.Unavailable("devices"))
		return
	}
	h.softDeleteEntity(w, r, "device.delete", func(tid, id string) error {
		return h.deps.Devices.SoftDelete(r.Context(), tid, id)
	})
}

func (h *Handler) restoreDevice(w http.ResponseWriter, r *http.Request) {
	if h.deps.Devices == nil {
		httpx.WriteError(w, apperr.Unavailable("devices"))
		return
	}
	h.restoreEntity(w, r, "device.restore", func(tid, id string) error {
		return h.deps.Devices.Restore(r.Context(), tid, id)
	})
}

func (h *Handler) deleteWorkOrder(w http.ResponseWriter, r *http.Request) {
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Unavailable("catalog"))
		return
	}
	h.softDeleteEntity(w, r, "work_order.delete", func(tid, id string) error {
		return h.deps.Catalog.SoftDeleteWorkOrder(r.Context(), tid, id)
	})
}

func (h *Handler) restoreWorkOrder(w http.ResponseWriter, r *http.Request) {
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Unavailable("catalog"))
		return
	}
	h.restoreEntity(w, r, "work_order.restore", func(tid, id string) error {
		return h.deps.Catalog.RestoreWorkOrder(r.Context(), tid, id)
	})
}

func (h *Handler) restoreAsset(w http.ResponseWriter, r *http.Request) {
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Unavailable("catalog"))
		return
	}
	h.restoreEntity(w, r, "asset.restore", func(tid, id string) error {
		return h.deps.Catalog.RestoreAsset(r.Context(), tid, id)
	})
}

func (h *Handler) restoreSite(w http.ResponseWriter, r *http.Request) {
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Unavailable("catalog"))
		return
	}
	h.restoreEntity(w, r, "site.restore", func(tid, id string) error {
		return h.deps.Catalog.RestoreSite(r.Context(), tid, id)
	})
}

func (h *Handler) restoreGeofence(w http.ResponseWriter, r *http.Request) {
	if h.deps.Geofences == nil {
		httpx.WriteError(w, apperr.Unavailable("geofences"))
		return
	}
	h.restoreEntity(w, r, "geofence.restore", func(tid, id string) error {
		return h.deps.Geofences.Restore(r.Context(), tid, id)
	})
}

func (h *Handler) getRetentionSettings(w http.ResponseWriter, r *http.Request) {
	if !h.requireDataGovernance(w, r) {
		return
	}
	if h.deps.Retention == nil {
		httpx.WriteError(w, apperr.Unavailable("retention settings unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.deps.Retention.Get(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) patchRetentionSettings(w http.ResponseWriter, r *http.Request) {
	if !h.requireDataGovernance(w, r) {
		return
	}
	if h.deps.Retention == nil {
		httpx.WriteError(w, apperr.Unavailable("retention settings unavailable"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var body retention.PatchInput
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.deps.Retention.Patch(r.Context(), tid, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "retention.update", tid)
	httpx.WriteJSON(w, http.StatusOK, out)
}
