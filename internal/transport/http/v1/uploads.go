package v1

import (
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/ostoul/ostoul-api/internal/platform/httpx"
	"github.com/ostoul/ostoul-api/internal/platform/storage"
	"github.com/ostoul/ostoul-api/pkg/apperr"
)

var allowedImageTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
}

func (h *Handler) putVehiclePhoto(w http.ResponseWriter, r *http.Request) {
	h.putEntityPhoto(w, r, "vehicle")
}

func (h *Handler) deleteVehiclePhoto(w http.ResponseWriter, r *http.Request) {
	h.deleteEntityPhoto(w, r, "vehicle")
}

func (h *Handler) putDriverPhoto(w http.ResponseWriter, r *http.Request) {
	h.putEntityPhoto(w, r, "driver")
}

func (h *Handler) deleteDriverPhoto(w http.ResponseWriter, r *http.Request) {
	h.deleteEntityPhoto(w, r, "driver")
}

func (h *Handler) putAssetPhoto(w http.ResponseWriter, r *http.Request) {
	h.putEntityPhoto(w, r, "asset")
}

func (h *Handler) deleteAssetPhoto(w http.ResponseWriter, r *http.Request) {
	h.deleteEntityPhoto(w, r, "asset")
}

func (h *Handler) putEntityPhoto(w http.ResponseWriter, r *http.Request, entityType string) {
	if h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	id := r.PathValue("id")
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

	oldKey, err := h.photoKey(r, tid, entityType, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	key := storage.ObjectKey(tid, entityType, id, "photo", header.Filename)
	if err := h.deps.Storage.Put(r.Context(), key, file, header.Size, ct); err != nil {
		httpx.WriteError(w, err)
		return
	}

	result, err := h.setPhotoKey(r, tid, entityType, id, key)
	if err != nil {
		_ = h.deps.Storage.Delete(r.Context(), key)
		httpx.WriteError(w, err)
		return
	}
	if oldKey != "" && oldKey != key {
		_ = h.deps.Storage.Delete(r.Context(), oldKey)
	}
	h.recordAudit(r, tid, entityType+".photo", id)
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) deleteEntityPhoto(w http.ResponseWriter, r *http.Request, entityType string) {
	if h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	id := r.PathValue("id")
	oldKey, err := h.photoKey(r, tid, entityType, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	result, err := h.setPhotoKey(r, tid, entityType, id, "")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if oldKey != "" {
		_ = h.deps.Storage.Delete(r.Context(), oldKey)
	}
	h.recordAudit(r, tid, entityType+".photo.delete", id)
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) getEntityPhoto(w http.ResponseWriter, r *http.Request) {
	if h.deps.Storage == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	entityType := r.PathValue("entityType")
	id := r.PathValue("entityId")
	key, err := h.photoKey(r, tid, entityType, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if key == "" {
		httpx.WriteError(w, apperr.NotFound("photo"))
		return
	}
	h.streamBlob(w, r, key, "", "inline")
}

func (h *Handler) downloadComplianceDoc(w http.ResponseWriter, r *http.Request) {
	if h.deps.Storage == nil || h.deps.Catalog == nil {
		httpx.WriteError(w, apperr.Unavailable("storage not configured"))
		return
	}
	tid, err := tenant(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	doc, err := h.deps.Catalog.GetComplianceDoc(r.Context(), tid, r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if doc.StorageKey == "" {
		httpx.WriteError(w, apperr.NotFound("file"))
		return
	}
	disp := "attachment"
	filename := doc.OriginalName
	if filename == "" {
		filename = doc.Doc
	}
	h.streamBlob(w, r, doc.StorageKey, doc.MimeType, disp+`; filename="`+path.Base(filename)+`"`)
}

func (h *Handler) streamBlob(w http.ResponseWriter, r *http.Request, key, contentType, disposition string) {
	obj, err := h.deps.Storage.Get(r.Context(), key)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer obj.Body.Close()
	ct := contentType
	if ct == "" {
		ct = obj.ContentType
	}
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	if disposition != "" {
		w.Header().Set("Content-Disposition", disposition)
	}
	if obj.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(obj.Size, 10))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, obj.Body)
}

func (h *Handler) photoKey(r *http.Request, tid, entityType, id string) (string, error) {
	switch entityType {
	case "vehicle":
		if h.deps.Vehicles == nil {
			return "", apperr.Unavailable("vehicles")
		}
		v, err := h.deps.Vehicles.Get(r.Context(), tid, id)
		if err != nil {
			return "", err
		}
		return v.PhotoKey, nil
	case "driver":
		if h.deps.Catalog == nil {
			return "", apperr.Unavailable("catalog")
		}
		d, err := h.deps.Catalog.GetDriver(r.Context(), tid, id)
		if err != nil {
			return "", err
		}
		return d.PhotoKey, nil
	case "asset":
		if h.deps.Catalog == nil {
			return "", apperr.Unavailable("catalog")
		}
		a, err := h.deps.Catalog.GetAsset(r.Context(), tid, id)
		if err != nil {
			return "", err
		}
		return a.PhotoKey, nil
	default:
		return "", apperr.Validation("unsupported entity type")
	}
}

func (h *Handler) setPhotoKey(r *http.Request, tid, entityType, id, key string) (any, error) {
	switch entityType {
	case "vehicle":
		return h.deps.Vehicles.SetPhotoKey(r.Context(), tid, id, key)
	case "driver":
		return h.deps.Catalog.SetDriverPhotoKey(r.Context(), tid, id, key)
	case "asset":
		return h.deps.Catalog.SetAssetPhotoKey(r.Context(), tid, id, key)
	default:
		return nil, apperr.Validation("unsupported entity type")
	}
}

func parseUpload(r *http.Request, field string, maxBytes int64) (multipart.File, *multipart.FileHeader, error) {
	if err := r.ParseMultipartForm(maxBytes + (1 << 20)); err != nil {
		return nil, nil, apperr.Validation("invalid multipart form",
			apperr.FieldIssue{Field: field, Issue: "parse failed"})
	}
	file, header, err := r.FormFile(field)
	if err != nil {
		return nil, nil, apperr.Validation("file is required",
			apperr.FieldIssue{Field: field, Issue: "required"})
	}
	if header.Size > maxBytes {
		_ = file.Close()
		return nil, nil, apperr.Validation("file too large",
			apperr.FieldIssue{Field: field, Issue: "max " + strconv.FormatInt(maxBytes, 10) + " bytes"})
	}
	return file, header, nil
}

func sniffImageType(filename string) string {
	switch strings.ToLower(path.Ext(filename)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	default:
		return "application/octet-stream"
	}
}
