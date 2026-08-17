package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"underwater-conservation/internal/domain"
	"underwater-conservation/internal/service"
)

type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/warehouses", h.handleCreateWarehouse)
	mux.HandleFunc("/containers", h.handleCreateContainer)
	mux.HandleFunc("/batches", h.handleCreateBatch)
	mux.HandleFunc("/artifacts/pending", h.handleListPending)
	mux.HandleFunc("/artifacts", h.handleIngestArtifact)
	mux.HandleFunc("/artifacts/", h.handleArtifactAction)
	mux.HandleFunc("/containers/", h.handleContainerAction)
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrInvalidInput):
		status = http.StatusBadRequest
	case errors.Is(err, domain.ErrCapacityExceeded),
		errors.Is(err, domain.ErrMaterialIncompatible),
		errors.Is(err, domain.ErrNoFreeSlot),
		errors.Is(err, domain.ErrArtifactNotPending),
		errors.Is(err, domain.ErrArtifactNotAssigned),
		errors.Is(err, domain.ErrArtifactAlreadyRegular),
		errors.Is(err, domain.ErrObservationTimeNotIncreasing),
		errors.Is(err, domain.ErrSameWarehouse):
		status = http.StatusConflict
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

type createWarehouseRequest struct {
	Name       string `json:"name"`
	TotalSlots int    `json:"total_slots"`
}

func (h *Handler) handleCreateWarehouse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	var req createWarehouseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	wh, err := h.svc.CreateWarehouse(req.Name, req.TotalSlots)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, wh)
}

type createContainerRequest struct {
	Material    domain.ContainerMaterial `json:"material"`
	Capacity    int                      `json:"capacity"`
	WarehouseID string                   `json:"warehouse_id"`
}

func (h *Handler) handleCreateContainer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	var req createContainerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	c, err := h.svc.CreateContainer(req.Material, req.Capacity, req.WarehouseID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

type createBatchRequest struct {
	DivedAt     time.Time `json:"dived_at"`
	Location    string    `json:"location"`
	Description string    `json:"description"`
}

func (h *Handler) handleCreateBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	var req createBatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	b, err := h.svc.CreateBatch(req.DivedAt, req.Location, req.Description)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, b)
}

type ingestArtifactRequest struct {
	Name      string           `json:"name"`
	Material  domain.Material  `json:"material"`
	BatchID   string           `json:"batch_id"`
	RiskLevel domain.RiskLevel `json:"risk_level"`
}

func (h *Handler) handleIngestArtifact(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	var req ingestArtifactRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	a, err := h.svc.IngestArtifact(req.Name, req.Material, req.BatchID, req.RiskLevel)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (h *Handler) handleListPending(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	list, err := h.svc.ListPendingArtifacts()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

type assignContainerRequest struct {
	ContainerID string `json:"container_id"`
}

func (h *Handler) handleArtifactAction(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/artifacts/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	artifactID := parts[0]
	action := parts[1]

	switch action {
	case "assign-container":
		if r.Method != http.MethodPost {
			writeError(w, domain.ErrInvalidInput)
			return
		}
		var req assignContainerRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, domain.ErrInvalidInput)
			return
		}
		err := h.svc.AssignContainer(artifactID, req.ContainerID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})

	case "observations":
		if r.Method != http.MethodPost {
			writeError(w, domain.ErrInvalidInput)
			return
		}
		var req struct {
			RecordedAt      time.Time `json:"recorded_at"`
			MoistureContent float64   `json:"moisture_content"`
			IsAbnormal      bool      `json:"is_abnormal"`
			Note            string    `json:"note"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, domain.ErrInvalidInput)
			return
		}
		obs, err := h.svc.AddObservation(artifactID, req.RecordedAt, req.MoistureContent, req.IsAbnormal, req.Note)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, obs)

	default:
		writeError(w, domain.ErrInvalidInput)
	}
}

type handoverRequest struct {
	ToWarehouseID string `json:"to_warehouse_id"`
	Operator      string `json:"operator"`
}

func (h *Handler) handleContainerAction(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/containers/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	containerID := parts[0]
	action := parts[1]

	if action != "handover" {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, domain.ErrInvalidInput)
		return
	}

	var req handoverRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, domain.ErrInvalidInput)
		return
	}
	err := h.svc.HandoverContainer(containerID, req.ToWarehouseID, req.Operator)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
