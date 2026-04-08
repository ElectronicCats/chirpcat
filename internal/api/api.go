// Package api provides the REST API endpoints for ChirpCat.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"
	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/gateway"
	"github.com/electroniccats/chirpcat/internal/store"
)

// API provides the HTTP/JSON REST API for ChirpCat
type API struct {
	config     *config.Config
	store      *store.Store
	gatewayMgr *gateway.Manager
	server     *http.Server
	router     *mux.Router
}

// NewAPI creates a new API instance
func NewAPI(cfg *config.Config, store *store.Store, gatewayMgr *gateway.Manager) *API {
	return &API{
		config:     cfg,
		store:      store,
		gatewayMgr: gatewayMgr,
		router:     mux.NewRouter(),
	}
}

// Start begins listening for HTTP requests
func (a *API) Start(ctx context.Context) error {
	if !a.config.API.Enabled {
		return nil
	}

	a.setupRoutes()

	a.server = &http.Server{
		Addr:    a.config.API.ListenAddress,
		Handler: a.router,
	}

	go func() {
		if err := a.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			// Log error
		}
	}()

	return nil
}

// Stop shuts down the HTTP server
func (a *API) Stop(ctx context.Context) error {
	if a.server != nil {
		return a.server.Shutdown(ctx)
	}
	return nil
}

// setupRoutes configures all API routes
func (a *API) setupRoutes() {
	a.router.HandleFunc("/health", a.handleHealth).Methods("GET")

	api := a.router.PathPrefix("/api/v1").Subrouter()
	api.Use(a.corsMiddleware)

	// Packets
	api.HandleFunc("/packets", a.handleGetPackets).Methods("GET")
	api.HandleFunc("/packets/{id}", a.handleGetPacket).Methods("GET")

	// Clusters
	api.HandleFunc("/clusters", a.handleGetClusters).Methods("GET")

	// Targets
	api.HandleFunc("/targets", a.handleGetTargets).Methods("GET")
	api.HandleFunc("/targets/{id}", a.handleGetTarget).Methods("GET")
	api.HandleFunc("/targets/{id}/ignore", a.handleIgnoreTarget).Methods("POST")
	api.HandleFunc("/targets/{id}/assign", a.handleAssignTarget).Methods("POST")

	// Workers
	api.HandleFunc("/workers", a.handleGetWorkers).Methods("GET")
	api.HandleFunc("/workers", a.handleRegisterWorker).Methods("POST")
	api.HandleFunc("/workers/{id}", a.handleGetWorker).Methods("GET")
	api.HandleFunc("/workers/{id}/heartbeat", a.handleWorkerHeartbeat).Methods("POST")

	// Tasks
	api.HandleFunc("/tasks", a.handleGetTasks).Methods("GET")
	api.HandleFunc("/tasks", a.handleCreateTask).Methods("POST")
	api.HandleFunc("/tasks/{id}", a.handleGetTask).Methods("GET")
	api.HandleFunc("/tasks/{id}/cancel", a.handleCancelTask).Methods("POST")

	// Status
	api.HandleFunc("/status", a.handleGetStatus).Methods("GET")

	// Configuration
	api.HandleFunc("/config", a.handleGetConfig).Methods("GET")
}

// corsMiddleware adds CORS headers
func (a *API) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.config.API.EnableCORS {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		}
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handleHealth returns basic health status
func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	a.respondJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "healthy",
		"timestamp": time.Now().UTC(),
	})
}

// handleGetPackets returns recent packets
func (a *API) handleGetPackets(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	limit := 100
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil {
			limit = parsed
		}
	}

	packets, err := a.store.GetRecentPackets(ctx, limit, time.Now())
	if err != nil {
		a.respondError(w, http.StatusInternalServerError, "failed to get packets")
		return
	}

	a.respondJSON(w, http.StatusOK, map[string]interface{}{
		"packets": packets,
		"count":   len(packets),
	})
}

// handleGetPacket returns a single packet by ID
func (a *API) handleGetPacket(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	packetID := vars["id"]
	_ = packetID

	a.respondError(w, http.StatusNotImplemented, "single packet fetch not implemented")
}

// handleGetClusters returns all packet clusters
func (a *API) handleGetClusters(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	clusters, err := a.store.GetPacketClusters(ctx)
	if err != nil {
		a.respondError(w, http.StatusInternalServerError, "failed to get clusters")
		return
	}

	a.respondJSON(w, http.StatusOK, map[string]interface{}{
		"clusters": clusters,
		"count":    len(clusters),
	})
}

// handleGetTargets returns all detected targets
func (a *API) handleGetTargets(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	targets, err := a.store.GetTargets(ctx)
	if err != nil {
		a.respondError(w, http.StatusInternalServerError, "failed to get targets")
		return
	}

	a.respondJSON(w, http.StatusOK, map[string]interface{}{
		"targets": targets,
		"count":   len(targets),
	})
}

// handleGetTarget returns a single target by ID
func (a *API) handleGetTarget(w http.ResponseWriter, r *http.Request) {
	a.respondError(w, http.StatusNotImplemented, "target fetch not implemented")
}

// handleIgnoreTarget marks a target as ignored
func (a *API) handleIgnoreTarget(w http.ResponseWriter, r *http.Request) {
	a.respondError(w, http.StatusNotImplemented, "ignore not implemented")
}

// handleAssignTarget assigns a target to a worker
func (a *API) handleAssignTarget(w http.ResponseWriter, r *http.Request) {
	a.respondError(w, http.StatusNotImplemented, "assign not implemented")
}

// handleGetWorkers returns all registered workers
func (a *API) handleGetWorkers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	workers, err := a.store.GetWorkers(ctx)
	if err != nil {
		a.respondError(w, http.StatusInternalServerError, "failed to get workers")
		return
	}

	a.respondJSON(w, http.StatusOK, map[string]interface{}{
		"workers": workers,
		"count":   len(workers),
	})
}

// handleRegisterWorker registers a new worker
func (a *API) handleRegisterWorker(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WorkerID           string   `json:"worker_id"`
		Name               string   `json:"name"`
		Capabilities       []string `json:"capabilities"`
		BandsSupported     []string `json:"bands_supported"`
		MaxConcurrentTasks int      `json:"max_concurrent_tasks"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	worker := &core.Worker{
		WorkerID:           req.WorkerID,
		Name:               req.Name,
		Status:             core.WorkerOnline,
		BandsSupported:     req.BandsSupported,
		MaxConcurrentTasks: req.MaxConcurrentTasks,
		LastHeartbeat:      time.Now(),
		RegisteredAt:       time.Now(),
	}
	// Convert capabilities
	for _, cap := range req.Capabilities {
		worker.Capabilities = append(worker.Capabilities, core.WorkerCapability(cap))
	}

	if err := a.store.InsertWorker(worker); err != nil {
		a.respondError(w, http.StatusInternalServerError, "failed to register worker")
		return
	}

	a.respondJSON(w, http.StatusCreated, worker)
}

// handleGetWorker returns a single worker by ID
func (a *API) handleGetWorker(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	workerID := vars["id"]

	ctx := r.Context()
	worker, err := a.store.GetWorker(ctx, workerID)
	if err != nil {
		a.respondError(w, http.StatusNotFound, "worker not found")
		return
	}

	a.respondJSON(w, http.StatusOK, worker)
}

// handleWorkerHeartbeat updates worker heartbeat
func (a *API) handleWorkerHeartbeat(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	workerID := vars["id"]

	if err := a.store.UpdateWorkerHeartbeat(workerID); err != nil {
		a.respondError(w, http.StatusNotFound, "worker not found")
		return
	}

	a.respondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleGetTasks returns tasks
func (a *API) handleGetTasks(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tasks, err := a.store.GetTasks(ctx, nil)
	if err != nil {
		a.respondError(w, http.StatusInternalServerError, "failed to get tasks")
		return
	}

	a.respondJSON(w, http.StatusOK, map[string]interface{}{
		"tasks": tasks,
		"count": len(tasks),
	})
}

// handleCreateTask creates a new task
func (a *API) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Type       string                 `json:"type"`
		TargetID   string                 `json:"target_id"`
		WorkerID   string                 `json:"worker_id"`
		Parameters map[string]interface{} `json:"parameters"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	task := &core.Task{
		TaskID:     generateTaskID(),
		Type:       core.TaskType(req.Type),
		TargetID:   req.TargetID,
		WorkerID:   req.WorkerID,
		Status:     core.TaskPending,
		Parameters: req.Parameters,
		CreatedAt:  time.Now(),
	}

	if err := a.store.InsertTask(task); err != nil {
		a.respondError(w, http.StatusInternalServerError, "failed to create task")
		return
	}

	a.respondJSON(w, http.StatusCreated, task)
}

// handleGetTask returns a single task by ID
func (a *API) handleGetTask(w http.ResponseWriter, r *http.Request) {
	a.respondError(w, http.StatusNotImplemented, "task fetch not implemented")
}

// handleCancelTask cancels a task
func (a *API) handleCancelTask(w http.ResponseWriter, r *http.Request) {
	a.respondError(w, http.StatusNotImplemented, "cancel not implemented")
}

// handleGetStatus returns system status
func (a *API) handleGetStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	stats, err := a.store.GetStats(ctx)
	if err != nil {
		a.respondError(w, http.StatusInternalServerError, "failed to get status")
		return
	}

	gatewayStatus := a.gatewayMgr.GetStatus()

	a.respondJSON(w, http.StatusOK, map[string]interface{}{
		"stats":    stats,
		"gateways": gatewayStatus,
	})
}

// handleGetConfig returns current configuration
func (a *API) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	a.respondJSON(w, http.StatusOK, a.config)
}

// respondJSON writes a JSON response
func (a *API) respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// respondError writes an error response
func (a *API) respondError(w http.ResponseWriter, status int, message string) {
	a.respondJSON(w, status, map[string]interface{}{
		"error": message,
	})
}

// generateTaskID creates a unique task ID
func generateTaskID() string {
	return fmt.Sprintf("task-%d", time.Now().UnixNano())
}
