package v1

import (
	"net/http"
	"time"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/billing"
	"github.com/ostoul/ostoul-api/internal/maintenance"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/roles"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func (h *Handler) requireMaintenanceDepth(w http.ResponseWriter, r *http.Request) bool {
	return h.requireEntitlement(w, r, billing.EntitlementMaintenanceDepth)
}

func (h *Handler) maintenanceSvc(w http.ResponseWriter) maintenance.Service {
	if h.deps.Maintenance == nil {
		httpx.WriteError(w, apperr.Unavailable("maintenance depth unavailable"))
		return nil
	}
	return h.deps.Maintenance
}

func (h *Handler) listMaintenanceVendors(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListVendors(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createMaintenanceVendor(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var in maintenance.CreateVendorInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateVendor(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.vendor.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) patchMaintenanceVendor(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var in maintenance.PatchVendorInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchVendor(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.vendor.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteMaintenanceVendor(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	id := r.PathValue("id")
	if err := svc.DeleteVendor(r.Context(), tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.vendor.delete", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listMaintenanceTemplates(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListTemplates(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createMaintenanceTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var in maintenance.CreateTemplateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateTemplate(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.template.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) patchMaintenanceTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var in maintenance.PatchTemplateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchTemplate(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.template.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteMaintenanceTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	id := r.PathValue("id")
	if err := svc.DeleteTemplate(r.Context(), tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.template.delete", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) materializeMaintenanceTemplate(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var in maintenance.MaterializeInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.MaterializeTemplate(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.template.materialize", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) listWorkOrderLines(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListLines(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) addWorkOrderLine(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var in maintenance.CreateLineInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.AddLine(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.line.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) deleteWorkOrderLine(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	if err := svc.DeleteLine(r.Context(), tid, r.PathValue("id"), r.PathValue("lineId")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.line.delete", r.PathValue("lineId"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) submitWorkOrderApproval(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	h.mutateApproval(w, r, "submit")
}

func (h *Handler) approveWorkOrder(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersApprove) {
		return
	}
	h.mutateApproval(w, r, "approve")
}

func (h *Handler) rejectWorkOrder(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersApprove) {
		return
	}
	h.mutateApproval(w, r, "reject")
}

func (h *Handler) mutateApproval(w http.ResponseWriter, r *http.Request, action string) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	id := r.PathValue("id")
	var depth maintenance.WorkOrderDepth
	switch action {
	case "submit":
		depth, err = svc.SubmitApproval(r.Context(), tid, id)
	case "approve":
		depth, err = svc.Approve(r.Context(), tid, id)
	case "reject":
		depth, err = svc.Reject(r.Context(), tid, id)
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.approval."+action, id)
	httpx.WriteJSON(w, http.StatusOK, depth)
}

func (h *Handler) listWorkOrderAttachments(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListAttachments(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) addWorkOrderAttachment(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var in maintenance.CreateAttachmentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.AddAttachment(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.attachment.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) listComplianceDocTypes(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListDocTypes(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createComplianceDocType(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var in maintenance.CreateDocTypeInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateDocType(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.doc_type.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) patchComplianceDocType(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var in maintenance.PatchDocTypeInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchDocType(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.doc_type.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteComplianceDocType(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	id := r.PathValue("id")
	if err := svc.DeleteDocType(r.Context(), tid, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.doc_type.delete", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) verifyComplianceDoc(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersApprove) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	actor := ""
	if p, ok := auth.FromContext(r.Context()); ok {
		actor = p.UserID
	}
	if err := svc.VerifyComplianceDoc(r.Context(), tid, r.PathValue("id"), actor, body.Status); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.compliance.verify", r.PathValue("id"))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) getMaintenanceReminders(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetReminderSettings(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) patchMaintenanceReminders(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var in maintenance.PatchReminderInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchReminderSettings(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.reminders.patch", tid)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listMaintenanceHourSchedules(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListHourSchedules(r.Context(), tid, r.URL.Query().Get("vehicleId"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) createMaintenanceHourSchedule(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var in maintenance.CreateHourScheduleInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateHourSchedule(r.Context(), tid, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.hour_schedule.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) patchMaintenanceHourSchedule(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var in maintenance.PatchHourScheduleInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.PatchHourSchedule(r.Context(), tid, r.PathValue("id"), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.hour_schedule.patch", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteMaintenanceHourSchedule(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	if err := svc.DeleteHourSchedule(r.Context(), tid, r.PathValue("id")); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.hour_schedule.delete", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listMaintenancePMDue(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	res, err := svc.ListPMDue(r.Context(), tid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) listMaintenanceCostRollup(w http.ResponseWriter, r *http.Request) {
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.deps.Billing != nil {
		if err := h.deps.Billing.Require(r.Context(), tid, billing.EntitlementAnalytics); err != nil {
			if err2 := h.deps.Billing.Require(r.Context(), tid, billing.EntitlementMaintenanceDepth); err2 != nil {
				httpx.WriteError(w, err)
				return
			}
		}
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	now := time.Now().UTC()
	from, to := parseFromTo(r)
	if r.URL.Query().Get("from") == "" && r.URL.Query().Get("to") == "" {
		to = time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		from = time.Date(to.Year(), to.Month()-11, 1, 0, 0, 0, 0, time.UTC)
	}
	res, err := svc.MonthlyCostRollup(r.Context(), tid, from, to)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) listMaintenanceFaultTriage(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	q := r.URL.Query()
	res, err := svc.ListFaultTriage(r.Context(), tid, maintenance.FaultTriageFilter{
		Risk:      q.Get("risk"),
		Linked:    q.Get("linked"),
		VehicleID: q.Get("vehicleId"),
		Query:     q.Get("q"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) createMaintenanceFaultWorkOrder(w http.ResponseWriter, r *http.Request) {
	if !h.requireMaintenanceDepth(w, r) {
		return
	}
	if !h.requireCapability(w, r, roles.PermWorkOrdersWrite) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.maintenanceSvc(w)
	if svc == nil {
		return
	}
	var body maintenance.CreateFaultWorkOrderInput
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := svc.CreateFaultWorkOrder(r.Context(), tid, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "maintenance.fault_work_order.create", res.WorkOrderID)
	status := http.StatusCreated
	if !res.Created {
		status = http.StatusOK
	}
	httpx.WriteJSON(w, status, res)
}
