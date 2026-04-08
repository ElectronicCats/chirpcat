// Package dispatch handles worker registration, heartbeat tracking, and task assignment.
package dispatch

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/store"
)

// Dispatcher manages workers and task assignment.
type Dispatcher struct {
	cfg   *config.DispatcherConfig
	store *store.Store

	workers map[string]*workerState
	mu      sync.RWMutex

	taskQueue chan *core.Task
	events    chan *DispatchEvent

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// workerState tracks runtime worker state.
type workerState struct {
	worker      *core.Worker
	activeTasks map[string]bool
	lastSeen    time.Time
}

// DispatchEvent represents a dispatcher event.
type DispatchEvent struct {
	Type      string      `json:"type"`
	Timestamp time.Time   `json:"timestamp"`
	WorkerID  string      `json:"worker_id,omitempty"`
	TaskID    string      `json:"task_id,omitempty"`
	Data      interface{} `json:"data,omitempty"`
}

// NewDispatcher creates a new dispatcher.
func NewDispatcher(cfg *config.DispatcherConfig, store *store.Store) *Dispatcher {
	return &Dispatcher{
		cfg:       cfg,
		store:     store,
		workers:   make(map[string]*workerState),
		taskQueue: make(chan *core.Task, 100),
		events:    make(chan *DispatchEvent, 100),
	}
}

// Start begins the dispatcher loop.
func (d *Dispatcher) Start(ctx context.Context) error {
	if !d.cfg.Enabled {
		return nil
	}

	childCtx, cancel := context.WithCancel(ctx)
	d.cancel = cancel

	d.wg.Add(1)
	go d.run(childCtx)

	d.wg.Add(1)
	go d.heartbeatMonitor(childCtx)

	return nil
}

// Stop shuts down the dispatcher.
func (d *Dispatcher) Stop(ctx context.Context) error {
	if d.cancel != nil {
		d.cancel()
	}
	d.wg.Wait()
	return nil
}

// run is the main dispatcher loop.
func (d *Dispatcher) run(ctx context.Context) {
	defer d.wg.Done()

	for {
		select {
		case <-ctx.Done():
			return
		case task := <-d.taskQueue:
			d.assignTask(task)
		}
	}
}

// heartbeatMonitor checks for stale workers.
func (d *Dispatcher) heartbeatMonitor(ctx context.Context) {
	defer d.wg.Done()

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.checkWorkerHeartbeats()
		}
	}
}

// checkWorkerHeartbeats marks workers offline if heartbeat timeout exceeded.
func (d *Dispatcher) checkWorkerHeartbeats() {
	d.mu.Lock()
	defer d.mu.Unlock()

	timeout := time.Duration(d.cfg.HeartbeatTimeoutSeconds) * time.Second
	now := time.Now()

	for workerID, state := range d.workers {
		if now.Sub(state.lastSeen) > timeout {
			state.worker.Status = core.WorkerOffline
			d.store.UpdateWorkerStatus(workerID, core.WorkerOffline)
			d.emitEvent("worker_timeout", workerID, "", nil)
		}
	}
}

// RegisterWorker registers a new worker.
func (d *Dispatcher) RegisterWorker(worker *core.Worker) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	worker.RegisteredAt = time.Now()
	worker.LastHeartbeat = time.Now()
	worker.Status = core.WorkerOnline

	d.workers[worker.WorkerID] = &workerState{
		worker:      worker,
		activeTasks: make(map[string]bool),
		lastSeen:    time.Now(),
	}

	if err := d.store.InsertWorker(worker); err != nil {
		return err
	}

	d.emitEvent("worker_registered", worker.WorkerID, "", worker)
	return nil
}

// ProcessHeartbeat updates worker heartbeat.
func (d *Dispatcher) ProcessHeartbeat(workerID string, currentTasks int) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	state, exists := d.workers[workerID]
	if !exists {
		return fmt.Errorf("worker not found: %s", workerID)
	}

	state.lastSeen = time.Now()
	state.worker.LastHeartbeat = time.Now()
	state.worker.CurrentTasks = currentTasks

	if state.worker.Status == core.WorkerOffline {
		state.worker.Status = core.WorkerOnline
	}

	d.store.UpdateWorkerHeartbeat(workerID)
	return nil
}

// SubmitTask queues a task for assignment.
func (d *Dispatcher) SubmitTask(task *core.Task) error {
	// Validate transmit tasks are allowed
	if task.Type == "transmit" && !d.cfg.TransmitEnabled {
		return fmt.Errorf("transmit tasks are disabled (lab-only, enable in config)")
	}

	task.Status = core.TaskPending
	task.CreatedAt = time.Now()

	if err := d.store.InsertTask(task); err != nil {
		return err
	}

	select {
	case d.taskQueue <- task:
		d.emitEvent("task_submitted", "", task.TaskID, task)
		return nil
	default:
		return fmt.Errorf("task queue full")
	}
}

// assignTask assigns a task to an available worker.
func (d *Dispatcher) assignTask(task *core.Task) {
	d.mu.Lock()
	defer d.mu.Unlock()

	// Find available worker
	var bestWorker *workerState
	minLoad := int(999)

	for _, state := range d.workers {
		if state.worker.Status != core.WorkerOnline {
			continue
		}
		if len(state.activeTasks) >= state.worker.MaxConcurrentTasks {
			continue
		}
		if len(state.activeTasks) < minLoad {
			minLoad = len(state.activeTasks)
			bestWorker = state
		}
	}

	if bestWorker == nil {
		// No available worker, requeue
		go func() {
			time.Sleep(5 * time.Second)
			d.taskQueue <- task
		}()
		return
	}

	// Assign task
	task.WorkerID = bestWorker.worker.WorkerID
	task.Status = core.TaskRunning
	now := time.Now()
	task.StartedAt = &now

	bestWorker.activeTasks[task.TaskID] = true

	d.store.UpdateTaskAssignment(task.TaskID, task.WorkerID, core.TaskRunning)
	d.emitEvent("task_assigned", task.WorkerID, task.TaskID, task)
}

// CompleteTask marks a task as completed.
func (d *Dispatcher) CompleteTask(taskID string, result map[string]interface{}, errMsg string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	task, err := d.store.GetTask(taskID)
	if err != nil {
		return err
	}

	var status core.TaskStatus
	if errMsg != "" {
		status = core.TaskFailed
	} else {
		status = core.TaskCompleted
	}

	if state, exists := d.workers[task.WorkerID]; exists {
		delete(state.activeTasks, taskID)
	}

	d.store.UpdateTaskStatus(taskID, status, result, errMsg)
	d.emitEvent("task_completed", task.WorkerID, taskID, task)
	return nil
}

// GetAvailableWorkers returns workers that can accept tasks.
func (d *Dispatcher) GetAvailableWorkers() []*core.Worker {
	d.mu.RLock()
	defer d.mu.RUnlock()

	var available []*core.Worker
	for _, state := range d.workers {
		if state.worker.Status == core.WorkerOnline &&
			len(state.activeTasks) < state.worker.MaxConcurrentTasks {
			available = append(available, state.worker)
		}
	}
	return available
}

// GetWorkerTasks returns active tasks for a worker.
func (d *Dispatcher) GetWorkerTasks(workerID string) []string {
	d.mu.RLock()
	defer d.mu.RUnlock()

	state, exists := d.workers[workerID]
	if !exists {
		return nil
	}

	var tasks []string
	for taskID := range state.activeTasks {
		tasks = append(tasks, taskID)
	}
	return tasks
}

// Events returns the dispatcher event channel.
func (d *Dispatcher) Events() <-chan *DispatchEvent {
	return d.events
}

// emitEvent sends an event to the events channel.
func (d *Dispatcher) emitEvent(eventType, workerID, taskID string, data interface{}) {
	select {
	case d.events <- &DispatchEvent{
		Type:      eventType,
		Timestamp: time.Now(),
		WorkerID:  workerID,
		TaskID:    taskID,
		Data:      data,
	}:
	default:
	}
}
