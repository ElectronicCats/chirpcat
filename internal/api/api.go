// Package api provides the REST API endpoints for ChirpCat.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"log"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	"github.com/electroniccats/chirpcat/internal/analysis"
	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/dispatch"
	"github.com/electroniccats/chirpcat/internal/gateway"
	"github.com/electroniccats/chirpcat/internal/store"
	"github.com/electroniccats/chirpcat/internal/workerproto"
)

// API provides the HTTP/JSON REST API for ChirpCat
type API struct {
	config     *config.Config
	store      *store.Store
	gatewayMgr *gateway.Manager
	dispatcher *dispatch.Dispatcher
	analyzer   *analysis.Analyzer
	server     *http.Server
	router     *mux.Router
}

// NewAPI creates a new API instance
func NewAPI(cfg *config.Config, store *store.Store, gatewayMgr *gateway.Manager, dispatcher *dispatch.Dispatcher) *API {
	return &API{
		config:     cfg,
		store:      store,
		gatewayMgr: gatewayMgr,
		dispatcher: dispatcher,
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

	// Devices, findings and packet decode
	a.registerAnalysisRoutes(api)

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

	// Sweep
	api.HandleFunc("/sweep", a.handleGetSweep).Methods("GET")
	api.HandleFunc("/sweep", a.handleSetSweep).Methods("POST")
	api.HandleFunc("/coverage", a.handleGetCoverage).Methods("GET")

	// Configuration
	api.HandleFunc("/config", a.handleGetConfig).Methods("GET")

	// WebSocket for worker protocol
	api.HandleFunc("/ws/worker", a.handleWorkerWebSocket)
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

	packet, err := a.store.GetPacket(r.Context(), packetID)
	if err != nil {
		a.respondError(w, http.StatusNotFound, "packet not found")
		return
	}

	a.respondJSON(w, http.StatusOK, packet)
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
	vars := mux.Vars(r)
	targetID := vars["id"]

	target, err := a.store.GetTarget(r.Context(), targetID)
	if err != nil {
		a.respondError(w, http.StatusNotFound, "target not found")
		return
	}

	a.respondJSON(w, http.StatusOK, target)
}

// handleIgnoreTarget marks a target as ignored
func (a *API) handleIgnoreTarget(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	targetID := vars["id"]

	if err := a.store.UpdateTargetLabel(targetID, string(core.LabelIgnored)); err != nil {
		a.respondError(w, http.StatusNotFound, "target not found")
		return
	}

	a.respondJSON(w, http.StatusOK, map[string]string{"status": "ignored", "target_id": targetID})
}

// handleAssignTarget assigns a target to a worker by creating a follow_target task
func (a *API) handleAssignTarget(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	targetID := vars["id"]

	var req struct {
		WorkerID string `json:"worker_id"`
		TaskType string `json:"task_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	taskType := req.TaskType
	if taskType == "" {
		taskType = "follow_target"
	}

	task := &core.Task{
		TaskID:   generateTaskID(),
		Type:     core.TaskType(taskType),
		TargetID: targetID,
		WorkerID: req.WorkerID,
		Status:   core.TaskPending,
		CreatedAt: time.Now(),
	}

	if a.dispatcher != nil {
		if err := a.dispatcher.SubmitTask(task); err != nil {
			a.respondError(w, http.StatusInternalServerError, fmt.Sprintf("failed to submit task: %v", err))
			return
		}
	} else {
		if err := a.store.InsertTask(task); err != nil {
			a.respondError(w, http.StatusInternalServerError, "failed to create task")
			return
		}
	}

	a.respondJSON(w, http.StatusCreated, task)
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

	if a.dispatcher != nil {
		if err := a.dispatcher.RegisterWorker(worker); err != nil {
			a.respondError(w, http.StatusInternalServerError, "failed to register worker")
			return
		}
	} else {
		if err := a.store.InsertWorker(worker); err != nil {
			a.respondError(w, http.StatusInternalServerError, "failed to register worker")
			return
		}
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

	var req struct {
		CurrentTasks int `json:"current_tasks"`
	}
	// Body is optional for heartbeat
	json.NewDecoder(r.Body).Decode(&req)

	if a.dispatcher != nil {
		if err := a.dispatcher.ProcessHeartbeat(workerID, req.CurrentTasks); err != nil {
			a.respondError(w, http.StatusNotFound, "worker not found")
			return
		}
	} else {
		if err := a.store.UpdateWorkerHeartbeat(workerID); err != nil {
			a.respondError(w, http.StatusNotFound, "worker not found")
			return
		}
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

	if a.dispatcher != nil {
		if err := a.dispatcher.SubmitTask(task); err != nil {
			a.respondError(w, http.StatusInternalServerError, fmt.Sprintf("failed to submit task: %v", err))
			return
		}
	} else {
		if err := a.store.InsertTask(task); err != nil {
			a.respondError(w, http.StatusInternalServerError, "failed to create task")
			return
		}
	}

	a.respondJSON(w, http.StatusCreated, task)
}

// handleGetTask returns a single task by ID
func (a *API) handleGetTask(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	taskID := vars["id"]

	task, err := a.store.GetTask(taskID)
	if err != nil {
		a.respondError(w, http.StatusNotFound, "task not found")
		return
	}

	a.respondJSON(w, http.StatusOK, task)
}

// handleCancelTask cancels a task
func (a *API) handleCancelTask(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	taskID := vars["id"]

	if err := a.store.UpdateTaskStatus(taskID, core.TaskCancelled, nil, "cancelled by user"); err != nil {
		a.respondError(w, http.StatusNotFound, "task not found")
		return
	}

	a.respondJSON(w, http.StatusOK, map[string]string{"status": "cancelled", "task_id": taskID})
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

// handleGetSweep returns the current frequency sweep status.
func (a *API) handleGetSweep(w http.ResponseWriter, r *http.Request) {
	sweepCfg := a.config.Gateway.SemtechHAL.Sweep

	// Get current sub-band and lock state from the HAL backend status
	currentSubBand := 0
	lockedBand := 0
	fixedBand := 0
	enabled := sweepCfg.Enabled
	var bandHits interface{}
	backendActive := false
	if a.gatewayMgr != nil {
		for _, bs := range a.gatewayMgr.GetStatus() {
			if bs.Name == "semtech-hal" && bs.Running {
				backendActive = true
				if sb, ok := bs.BackendSpecific["current_subband"]; ok {
					if val, ok := sb.(int); ok {
						currentSubBand = val
					}
				}
				if lb, ok := bs.BackendSpecific["locked_band"]; ok {
					if val, ok := lb.(int); ok {
						lockedBand = val
					}
				}
				// A sub-band fixed at run time overrides the configuration.
				if val, ok := bs.BackendSpecific["fixed_subband"].(int); ok {
					fixedBand = val
				}
				if val, ok := bs.BackendSpecific["sweep_enabled"].(bool); ok {
					enabled = val
				}
				bandHits = bs.BackendSpecific["band_hits"]
			}
		}
	}

	bands := sweepCfg.SubBands
	if len(bands) == 0 {
		bands = []int{1, 2, 3, 4, 5, 6, 7, 8}
	}

	mode := "sweeping"
	if lockedBand > 0 {
		mode = fmt.Sprintf("locked:SB%d", lockedBand)
	}
	if fixedBand > 0 {
		mode = fmt.Sprintf("fixed:SB%d", fixedBand)
	}

	a.respondJSON(w, http.StatusOK, map[string]interface{}{
		"enabled":         enabled,
		"fixed_sub_band":  fixedBand,
		"backend_active":  backendActive,
		"current_subband": currentSubBand,
		"locked_band":     lockedBand,
		"mode":            mode,
		"dwell_time_ms":   sweepCfg.DwellTimeMs,
		"sub_bands":       bands,
		"band_hits":       bandHits,
		"backend":         a.config.Gateway.Backend,
	})
}

// handleSetSweep fixes the radio on one sub-band (1-8) or resumes the sweep
// (0). The choice lasts until the next restart; the configuration file is
// not changed.
func (a *API) handleSetSweep(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FixedSubBand *int `json:"fixed_sub_band"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.FixedSubBand == nil {
		a.respondError(w, http.StatusBadRequest, "body must be {\"fixed_sub_band\": N}, N from 0 (sweep) to 8")
		return
	}
	sb := *req.FixedSubBand
	if sb < 0 || sb > 8 {
		a.respondError(w, http.StatusBadRequest, "fixed_sub_band must be 0 (sweep) or 1 to 8")
		return
	}
	if a.gatewayMgr == nil {
		a.respondError(w, http.StatusServiceUnavailable, "no gateway backend is running")
		return
	}
	if err := a.gatewayMgr.SetFixedSubBand(sb); err != nil {
		a.respondError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	a.respondJSON(w, http.StatusOK, map[string]interface{}{"fixed_sub_band": sb})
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

// wsUpgrader configures the WebSocket upgrader for worker connections.
var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// handleWorkerWebSocket handles WebSocket connections from CatSniffer workers.
// Protocol flow: worker sends register -> server acks -> heartbeat loop + task assignment.
func (a *API) handleWorkerWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[ws-worker] upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	var workerID string

	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				log.Printf("[ws-worker] %s disconnected", workerID)
			} else {
				log.Printf("[ws-worker] read error: %v", err)
			}
			return
		}

		// Detect message type
		var base workerproto.Message
		if err := json.Unmarshal(message, &base); err != nil {
			a.wsError(conn, "invalid message format")
			continue
		}

		switch base.Type {
		case workerproto.TypeRegister:
			var reg workerproto.RegisterMessage
			if err := json.Unmarshal(message, &reg); err != nil {
				a.wsError(conn, "invalid register message")
				continue
			}
			workerID = reg.WorkerID

			worker := &core.Worker{
				WorkerID:           reg.WorkerID,
				Name:               reg.Name,
				BandsSupported:     reg.BandsSupported,
				MaxConcurrentTasks: reg.MaxConcurrentTasks,
			}
			for _, cap := range reg.Capabilities {
				worker.Capabilities = append(worker.Capabilities, core.WorkerCapability(cap))
			}

			if a.dispatcher != nil {
				if err := a.dispatcher.RegisterWorker(worker); err != nil {
					a.wsSend(conn, workerproto.RegisterAckMessage{
						Message: workerproto.Message{Type: workerproto.TypeRegisterAck, Timestamp: time.Now()},
						Success: false,
						Error:   err.Error(),
					})
					continue
				}
			}

			log.Printf("[ws-worker] registered: %s (%s)", reg.Name, reg.WorkerID)
			a.wsSend(conn, workerproto.RegisterAckMessage{
				Message:   workerproto.Message{Type: workerproto.TypeRegisterAck, Timestamp: time.Now(), WorkerID: workerID},
				Success:   true,
				SessionID: fmt.Sprintf("session-%d", time.Now().UnixNano()),
			})

		case workerproto.TypeHeartbeat:
			var hb workerproto.HeartbeatMessage
			if err := json.Unmarshal(message, &hb); err != nil {
				a.wsError(conn, "invalid heartbeat message")
				continue
			}

			if a.dispatcher != nil {
				a.dispatcher.ProcessHeartbeat(workerID, hb.CurrentTasks)
			}

			a.wsSend(conn, workerproto.HeartbeatAckMessage{
				Message: workerproto.Message{Type: workerproto.TypeHeartbeatAck, Timestamp: time.Now(), WorkerID: workerID},
				Success: true,
			})

		case workerproto.TypeTaskAccept:
			var accept workerproto.TaskAcceptMessage
			json.Unmarshal(message, &accept)
			log.Printf("[ws-worker] %s accepted task %s", workerID, accept.TaskID)

		case workerproto.TypeTaskReject:
			var reject workerproto.TaskRejectMessage
			json.Unmarshal(message, &reject)
			log.Printf("[ws-worker] %s rejected task %s: %s", workerID, reject.TaskID, reject.Reason)

		case workerproto.TypeTaskResult:
			var result workerproto.TaskResultMessage
			if err := json.Unmarshal(message, &result); err != nil {
				a.wsError(conn, "invalid task result message")
				continue
			}
			errMsg := ""
			if !result.Success {
				errMsg = "task failed"
			}
			if a.dispatcher != nil {
				a.dispatcher.CompleteTask(result.TaskID, result.ResultData, errMsg)
			}
			log.Printf("[ws-worker] %s completed task %s (packets: %d, duration: %.1fs)",
				workerID, result.TaskID, result.PacketsCaptured, result.DurationSecs)

		case workerproto.TypeTaskProgress:
			var progress workerproto.TaskProgressMessage
			json.Unmarshal(message, &progress)
			log.Printf("[ws-worker] %s task %s progress: %.0f%% (%d packets)",
				workerID, progress.TaskID, progress.Progress*100, progress.PacketsSeen)

		case workerproto.TypeTaskError:
			var taskErr workerproto.TaskErrorMessage
			json.Unmarshal(message, &taskErr)
			if a.dispatcher != nil {
				a.dispatcher.CompleteTask(taskErr.TaskID, nil, taskErr.Error)
			}
			log.Printf("[ws-worker] %s task %s error: %s", workerID, taskErr.TaskID, taskErr.Error)

		default:
			log.Printf("[ws-worker] unknown message type: %s", base.Type)
		}
	}
}

// wsSend sends a JSON message over the WebSocket.
func (a *API) wsSend(conn *websocket.Conn, msg interface{}) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	conn.WriteMessage(websocket.TextMessage, data)
}

// wsError sends an error message over the WebSocket.
func (a *API) wsError(conn *websocket.Conn, errMsg string) {
	a.wsSend(conn, map[string]interface{}{
		"type":  "error",
		"error": errMsg,
	})
}
