package v1

import (
	"net/http"
	"strings"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/catalog"
	"github.com/ostoul/ostoul-api/internal/flags"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) catalogCreate(w http.ResponseWriter, r *http.Request, action string, run func(tenantID string) (any, error)) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}
	out, err := run(tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, action, auditEntityID(out))
	httpx.WriteJSON(w, http.StatusCreated, out)
}

func (h *Handler) catalogWrite(w http.ResponseWriter, r *http.Request, action string, run func(tenantID string) (any, error)) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}
	out, err := run(tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if action != "" {
		ent := auditEntityID(out)
		if ent == "" {
			ent = r.PathValue("id")
		}
		h.recordAudit(r, tid, action, ent)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) catalogDelete(w http.ResponseWriter, r *http.Request, action string, run func(tenantID string) error) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}
	if err := run(tid); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, action, r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) createDriver(w http.ResponseWriter, r *http.Request) {
	var body catalog.Driver
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "driver.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateDriver(r.Context(), tid, body)
	})
}

func (h *Handler) getDriver(w http.ResponseWriter, r *http.Request) {
	h.catalogWrite(w, r, "", func(tid string) (any, error) {
		return h.deps.Catalog.GetDriver(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) updateDriver(w http.ResponseWriter, r *http.Request) {
	var body catalog.Driver
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	h.catalogWrite(w, r, "driver.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateDriver(r.Context(), tid, body)
	})
}

func (h *Handler) assignDriverVehicle(w http.ResponseWriter, r *http.Request) {
	var body struct {
		VehicleID string `json:"vehicleId"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if body.VehicleID == "" {
		httpx.WriteError(w, apperr.Validation("vehicleId is required"))
		return
	}
	h.catalogWrite(w, r, "driver.assign", func(tid string) (any, error) {
		return h.deps.Catalog.AssignVehicle(r.Context(), tid, r.PathValue("id"), body.VehicleID)
	})
}

func (h *Handler) createAsset(w http.ResponseWriter, r *http.Request) {
	var body catalog.Asset
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "asset.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateAsset(r.Context(), tid, body)
	})
}

func (h *Handler) getAsset(w http.ResponseWriter, r *http.Request) {
	h.catalogWrite(w, r, "", func(tid string) (any, error) {
		return h.deps.Catalog.GetAsset(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) updateAsset(w http.ResponseWriter, r *http.Request) {
	var body catalog.Asset
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	h.catalogWrite(w, r, "asset.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateAsset(r.Context(), tid, body)
	})
}

func (h *Handler) deleteAsset(w http.ResponseWriter, r *http.Request) {
	h.catalogDelete(w, r, "asset.delete", func(tid string) error {
		return h.deps.Catalog.DeleteAsset(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) createVehicleClass(w http.ResponseWriter, r *http.Request) {
	var body catalog.VehicleClass
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "vehicle_class.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateVehicleClass(r.Context(), tid, body)
	})
}

func (h *Handler) updateVehicleClass(w http.ResponseWriter, r *http.Request) {
	var body catalog.VehicleClass
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	h.catalogWrite(w, r, "vehicle_class.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateVehicleClass(r.Context(), tid, body)
	})
}

func (h *Handler) deleteVehicleClass(w http.ResponseWriter, r *http.Request) {
	h.catalogDelete(w, r, "vehicle_class.delete", func(tid string) error {
		return h.deps.Catalog.DeleteVehicleClass(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) createVehicleGroup(w http.ResponseWriter, r *http.Request) {
	var body catalog.VehicleGroup
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "vehicle_group.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateVehicleGroup(r.Context(), tid, body)
	})
}

func (h *Handler) updateVehicleGroup(w http.ResponseWriter, r *http.Request) {
	var body catalog.VehicleGroup
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	h.catalogWrite(w, r, "vehicle_group.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateVehicleGroup(r.Context(), tid, body)
	})
}

func (h *Handler) deleteVehicleGroup(w http.ResponseWriter, r *http.Request) {
	h.catalogDelete(w, r, "vehicle_group.delete", func(tid string) error {
		return h.deps.Catalog.DeleteVehicleGroup(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) createCoPair(w http.ResponseWriter, r *http.Request) {
	var body catalog.CoPair
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "co_pair.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateCoPair(r.Context(), tid, body)
	})
}

func (h *Handler) updateCoPair(w http.ResponseWriter, r *http.Request) {
	var body catalog.CoPair
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	h.catalogWrite(w, r, "co_pair.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateCoPair(r.Context(), tid, body)
	})
}

func (h *Handler) createWorkOrder(w http.ResponseWriter, r *http.Request) {
	var body catalog.WorkOrder
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "work_order.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateWorkOrder(r.Context(), tid, body)
	})
}

func (h *Handler) getWorkOrder(w http.ResponseWriter, r *http.Request) {
	h.catalogWrite(w, r, "", func(tid string) (any, error) {
		return h.deps.Catalog.GetWorkOrder(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) updateWorkOrder(w http.ResponseWriter, r *http.Request) {
	var body catalog.WorkOrder
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	h.catalogWrite(w, r, "work_order.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateWorkOrder(r.Context(), tid, body)
	})
}

func (h *Handler) createSite(w http.ResponseWriter, r *http.Request) {
	var body catalog.Site
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "site.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateSite(r.Context(), tid, body)
	})
}

func (h *Handler) getSite(w http.ResponseWriter, r *http.Request) {
	h.catalogWrite(w, r, "", func(tid string) (any, error) {
		return h.deps.Catalog.GetSite(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) updateSite(w http.ResponseWriter, r *http.Request) {
	var body catalog.Site
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	h.catalogWrite(w, r, "site.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateSite(r.Context(), tid, body)
	})
}

func (h *Handler) deleteSite(w http.ResponseWriter, r *http.Request) {
	h.catalogDelete(w, r, "site.delete", func(tid string) error {
		return h.deps.Catalog.DeleteSite(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) createComplianceDoc(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		h.createComplianceDocMultipart(w, r, tid)
		return
	}

	var body catalog.ComplianceDoc
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "compliance.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateComplianceDoc(r.Context(), tid, body)
	})
}

func (h *Handler) createComplianceDocMultipart(w http.ResponseWriter, r *http.Request, tid string) {
	if h.deps.Storage == nil || h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	maxBytes := h.deps.MaxDocumentBytes
	if maxBytes <= 0 {
		maxBytes = 10 << 20
	}
	file, header, err := parseUpload(r, "file", maxBytes)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer file.Close()

	entityType := r.FormValue("entityType")
	entityID := r.FormValue("entityId")
	entity := r.FormValue("entity")
	docLabel := r.FormValue("doc")
	expiry := r.FormValue("expiry")
	if entityType == "" || docLabel == "" {
		httpx.WriteError(w, apperr.Validation("entityType and doc are required"))
		return
	}
	if entity == "" {
		entity = entityID
	}
	if entity == "" {
		httpx.WriteError(w, apperr.Validation("entity or entityId is required"))
		return
	}

	mime := header.Header.Get("Content-Type")
	if mime == "" {
		mime = "application/octet-stream"
	}
	key := storage.ObjectKey(tid, "compliance", entityID+"-"+entityType, "doc", header.Filename)
	if err := h.deps.Storage.Put(r.Context(), key, file, header.Size, mime); err != nil {
		httpx.WriteError(w, err)
		return
	}

	created, err := h.deps.Catalog.CreateComplianceDoc(r.Context(), tid, catalog.ComplianceDoc{
		Entity:       entity,
		EntityID:     entityID,
		EntityType:   entityType,
		Doc:          docLabel,
		Expiry:       expiry,
		Status:       "valid",
		StorageKey:   key,
		MimeType:     mime,
		SizeBytes:    header.Size,
		OriginalName: header.Filename,
	})
	if err != nil {
		_ = h.deps.Storage.Delete(r.Context(), key)
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "compliance.create", created.ID)
	httpx.WriteJSON(w, http.StatusCreated, created)
}

func (h *Handler) createWebhook(w http.ResponseWriter, r *http.Request) {
	var body catalog.Webhook
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "webhook.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateWebhook(r.Context(), tid, body)
	})
}

func (h *Handler) getWebhook(w http.ResponseWriter, r *http.Request) {
	h.catalogWrite(w, r, "", func(tid string) (any, error) {
		return h.deps.Catalog.GetWebhook(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) updateWebhook(w http.ResponseWriter, r *http.Request) {
	var body catalog.Webhook
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	h.catalogWrite(w, r, "webhook.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateWebhook(r.Context(), tid, body)
	})
}

func (h *Handler) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	h.catalogDelete(w, r, "webhook.delete", func(tid string) error {
		return h.deps.Catalog.DeleteWebhook(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) createDeviceModel(w http.ResponseWriter, r *http.Request) {
	var body catalog.DeviceModel
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if body.CatalogDepth && !h.requireEntitlement(w, r, billing.EntitlementHardwareCatalog) {
		return
	}
	h.catalogCreate(w, r, "device_model.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateDeviceModel(r.Context(), tid, body)
	})
}

func (h *Handler) updateDeviceModel(w http.ResponseWriter, r *http.Request) {
	var body catalog.DeviceModel
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	if body.CatalogDepth && !h.requireEntitlement(w, r, billing.EntitlementHardwareCatalog) {
		return
	}
	h.catalogWrite(w, r, "device_model.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateDeviceModel(r.Context(), tid, body)
	})
}

func (h *Handler) deleteDeviceModel(w http.ResponseWriter, r *http.Request) {
	h.catalogDelete(w, r, "device_model.delete", func(tid string) error {
		return h.deps.Catalog.DeleteDeviceModel(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) createFirmware(w http.ResponseWriter, r *http.Request) {
	var body catalog.FirmwareRelease
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "firmware.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateFirmware(r.Context(), tid, body)
	})
}

func (h *Handler) createOtaCampaign(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOTA) {
		return
	}
	var body catalog.OtaCampaign
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "ota.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateOtaCampaign(r.Context(), tid, body)
	})
}

func (h *Handler) getOtaCampaign(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOTA) {
		return
	}
	h.catalogWrite(w, r, "", func(tid string) (any, error) {
		return h.deps.Catalog.GetOtaCampaign(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) startOtaCampaign(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOTA) {
		return
	}
	if !h.requireFeatureFlag(w, r, flags.KeyOTAEnabled, true) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}
	out, err := h.deps.Catalog.StartOtaCampaign(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "ota.start", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) pauseOtaCampaign(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOTA) {
		return
	}
	h.catalogWrite(w, r, "ota.pause", func(tid string) (any, error) {
		return h.deps.Catalog.PauseOtaCampaign(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) resumeOtaCampaign(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOTA) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}
	out, err := h.deps.Catalog.ResumeOtaCampaign(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "ota.resume", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) cancelOtaCampaign(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOTA) {
		return
	}
	h.catalogWrite(w, r, "ota.cancel", func(tid string) (any, error) {
		return h.deps.Catalog.CancelOtaCampaign(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) retryFailedOtaCampaign(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOTA) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}
	out, err := h.deps.Catalog.RetryFailedOtaCampaign(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "ota.retry", out.ID)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) duplicateOtaCampaign(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementOTA) {
		return
	}
	h.catalogCreate(w, r, "ota.duplicate", func(tid string) (any, error) {
		return h.deps.Catalog.DuplicateOtaCampaign(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) createOrgUser(w http.ResponseWriter, r *http.Request) {
	var body catalog.OrgUser
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "user.create", func(tid string) (any, error) {
		if h.deps.Billing != nil {
			if err := h.deps.Billing.EnsureQuota(r.Context(), tid, billing.QuotaSeats); err != nil {
				return nil, err
			}
		}
		created, err := h.deps.Catalog.CreateOrgUser(r.Context(), tid, body)
		if err != nil {
			return nil, err
		}
		if h.deps.Identity != nil && strings.EqualFold(created.Status, "invited") && created.UserID != "" {
			orgName := tid
			inviter := ""
			if p, ok := auth.FromContext(r.Context()); ok {
				inviter = p.Name
				if inviter == "" {
					inviter = p.Email
				}
			}
			_ = h.deps.Identity.IssueInvite(r.Context(), created.UserID, created.Email, orgName, inviter)
		}
		return created, nil
	})
}

func (h *Handler) updateOrgUser(w http.ResponseWriter, r *http.Request) {
	var body catalog.OrgUser
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	h.catalogWrite(w, r, "user.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateOrgUser(r.Context(), tid, body)
	})
}

func (h *Handler) createApiKey(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAPIKeys) {
		return
	}
	var body catalog.ApiKey
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "api_key.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateApiKey(r.Context(), tid, body)
	})
}

func (h *Handler) rotateApiKey(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAPIKeys) {
		return
	}
	h.catalogWrite(w, r, "api_key.rotate", func(tid string) (any, error) {
		return h.deps.Catalog.RotateApiKey(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) revokeApiKey(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementAPIKeys) {
		return
	}
	h.catalogWrite(w, r, "api_key.revoke", func(tid string) (any, error) {
		return h.deps.Catalog.RevokeApiKey(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) createFeatureFlag(w http.ResponseWriter, r *http.Request) {
	var body catalog.FeatureFlag
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "feature_flag.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateFeatureFlag(r.Context(), tid, body)
	})
}

func (h *Handler) updateFeatureFlag(w http.ResponseWriter, r *http.Request) {
	var body catalog.FeatureFlag
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	h.catalogWrite(w, r, "feature_flag.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateFeatureFlag(r.Context(), tid, body)
	})
}

func (h *Handler) deleteFeatureFlag(w http.ResponseWriter, r *http.Request) {
	h.catalogDelete(w, r, "feature_flag.delete", func(tid string) error {
		return h.deps.Catalog.DeleteFeatureFlag(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) createGdprRequest(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementGDPR) {
		return
	}
	var body catalog.GdprRequest
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "gdpr.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateGdprRequest(r.Context(), tid, body)
	})
}

// offboardOrg queues a tenant-scoped GDPR deletion (subject tenant:{tid}).
func (h *Handler) offboardOrg(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementGDPR) {
		return
	}
	h.catalogCreate(w, r, "org.offboard", func(tid string) (any, error) {
		due := time.Now().UTC().Add(7 * 24 * time.Hour).Format(time.RFC3339)
		return h.deps.Catalog.CreateGdprRequest(r.Context(), tid, catalog.GdprRequest{
			Type:    "deletion",
			Subject: "tenant:" + tid,
			Due:     due,
		})
	})
}

func (h *Handler) createSsoConnection(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementSSO) {
		return
	}
	var body catalog.SsoConnection
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "sso.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateSsoConnection(r.Context(), tid, body)
	})
}

func (h *Handler) updateSsoConnection(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementSSO) {
		return
	}
	var body catalog.SsoConnection
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	h.catalogWrite(w, r, "sso.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateSsoConnection(r.Context(), tid, body)
	})
}

func (h *Handler) deleteSsoConnection(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementSSO) {
		return
	}
	h.catalogDelete(w, r, "sso.delete", func(tid string) error {
		return h.deps.Catalog.DeleteSsoConnection(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) testSsoConnection(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementSSO) {
		return
	}
	h.catalogWrite(w, r, "", func(tid string) (any, error) {
		return h.deps.Catalog.TestSsoConnection(r.Context(), tid, r.PathValue("id"))
	})
}

func (h *Handler) syncSsoConnection(w http.ResponseWriter, r *http.Request) {
	if !h.requireEntitlement(w, r, billing.EntitlementSSO) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Internal("catalog unavailable", nil))
		return
	}
	out, err := h.deps.Catalog.SyncSsoConnection(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, out)
}

func (h *Handler) listAlertRules(w http.ResponseWriter, r *http.Request) {
	h.writeCatalogList(w, r, func(tid string) (any, error) {
		return h.deps.Catalog.ListAlertRules(r.Context(), tid)
	})
}

func (h *Handler) createAlertRule(w http.ResponseWriter, r *http.Request) {
	var body catalog.AlertRule
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.catalogCreate(w, r, "alert_rule.create", func(tid string) (any, error) {
		return h.deps.Catalog.CreateAlertRule(r.Context(), tid, body)
	})
}

func (h *Handler) updateAlertRule(w http.ResponseWriter, r *http.Request) {
	var body catalog.AlertRule
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body.ID = r.PathValue("id")
	h.catalogWrite(w, r, "alert_rule.update", func(tid string) (any, error) {
		return h.deps.Catalog.UpdateAlertRule(r.Context(), tid, body)
	})
}

func (h *Handler) deleteAlertRule(w http.ResponseWriter, r *http.Request) {
	h.catalogDelete(w, r, "alert_rule.delete", func(tid string) error {
		return h.deps.Catalog.DeleteAlertRule(r.Context(), tid, r.PathValue("id"))
	})
}
