package v1

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/auth"
	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/internal/rental"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

func rentalActor(r *http.Request) string {
	if p, ok := auth.FromContext(r.Context()); ok {
		return p.UserID
	}
	return ""
}

func rentalIsAdmin(r *http.Request) bool {
	p, ok := auth.FromContext(r.Context())
	return ok && auth.HasPermission(p.Roles, auth.PermAdmin)
}

func (h *Handler) createRentalRenterReview(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var in rental.CreateRenterReviewInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.CreateRenterReview(r.Context(), tid, r.PathValue("id"), rentalActor(r), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.renter_review.create", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) getRentalRenterReview(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetRenterReview(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if item.Visibility == rental.ReviewHidden && !rentalIsAdmin(r) {
		httpx.WriteError(w, apperr.NotFound("rental_renter_review"))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) getRentalCustomerHistory(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	item, err := svc.GetCustomerHistory(r.Context(), tid, r.PathValue("id"), rentalIsAdmin(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) listRentalCustomerReviews(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	limit := 50
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	items, err := svc.ListCustomerReviews(r.Context(), tid, r.PathValue("id"), rentalIsAdmin(r), limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) flagRentalRenterReview(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var in rental.FlagRenterReviewInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.FlagRenterReview(r.Context(), tid, r.PathValue("id"), rentalActor(r), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.renter_review.flag", item.ID)
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) listRentalReviewFlags(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	items, err := svc.ListReviewFlags(r.Context(), tid, rental.ReviewFlagListFilter{
		Status: strings.TrimSpace(r.URL.Query().Get("status")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) resolveRentalReviewFlag(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var in rental.ResolveReviewFlagInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.ResolveReviewFlag(r.Context(), tid, r.PathValue("id"), rentalActor(r), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.renter_review.flag.resolve", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) setRentalRenterReviewVisibility(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	var raw struct {
		Visibility string `json:"visibility"`
	}
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	item, err := svc.SetReviewVisibility(r.Context(), tid, r.PathValue("id"), rentalActor(r), raw.Visibility)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.renter_review.visibility", item.ID)
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) uploadRentalReturnPhoto(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	if h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	agreementID := r.PathValue("id")
	a, err := svc.GetAgreement(r.Context(), tid, agreementID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	switch a.Status {
	case rental.StatusActive, rental.StatusReturned, rental.StatusClosed:
	default:
		httpx.WriteError(w, apperr.Conflict("photos allowed on active, returned, or closed agreements"))
		return
	}
	maxBytes := h.deps.MaxImageBytes
	if maxBytes <= 0 {
		maxBytes = 5 << 20
	}
	file, header, err := parseUpload(r, "file", maxBytes)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer file.Close()
	ct := header.Header.Get("Content-Type")
	if ct == "" || ct == "application/octet-stream" {
		ct = sniffImageType(header.Filename)
	}
	if !allowedImageTypes[ct] {
		httpx.WriteError(w, apperr.Validation("photo must be jpeg, png, or webp",
			apperr.FieldIssue{Field: "file", Issue: "invalid content type"}))
		return
	}
	key := storage.ObjectKey(tid, "rental_return", agreementID, "photo", header.Filename)
	if err := h.deps.Storage.Put(r.Context(), key, file, header.Size, ct); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ret, err := svc.AppendReturnPhoto(r.Context(), tid, agreementID, key)
	if err != nil {
		if apperr.IsNotFound(err) {
			h.recordAudit(r, tid, "rental.return.photo", agreementID)
			httpx.WriteJSON(w, http.StatusCreated, map[string]any{"key": key})
			return
		}
		_ = h.deps.Storage.Delete(r.Context(), key)
		httpx.WriteError(w, err)
		return
	}
	h.recordAudit(r, tid, "rental.return.photo", agreementID)
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"key": key, "return": ret})
}

func (h *Handler) getRentalReturnPhoto(w http.ResponseWriter, r *http.Request) {
	if !h.requireRental(w, r) {
		return
	}
	if h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	svc := h.rentalSvc(w)
	if svc == nil {
		return
	}
	ret, err := svc.GetReturn(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	idx, err := strconv.Atoi(strings.TrimSpace(r.PathValue("idx")))
	if err != nil || idx < 0 || idx >= len(ret.PhotoKeys) {
		httpx.WriteError(w, apperr.NotFound("rental_return_photo"))
		return
	}
	key := ret.PhotoKeys[idx]
	obj, err := h.deps.Storage.Get(r.Context(), key)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer obj.Body.Close()
	if obj.ContentType != "" {
		w.Header().Set("Content-Type", obj.ContentType)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("Content-Disposition", `inline; filename="rental-return"`)
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, obj.Body)
}
