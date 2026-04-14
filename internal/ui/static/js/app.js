// ChirpCat Web UI JavaScript

const App = {
  currentPage: null,
  data: null,
  eventSource: null,

  init() {
    this.connectEvents();
    this.startPolling();
  },

  render(page, data) {
    this.currentPage = page;
    this.data = data;

    const main = document.getElementById('app');
    main.innerHTML = this.getPageTemplate(page, data);
    this.bindEvents();
  },

  connectEvents() {
    if (this.eventSource) {
      this.eventSource.close();
    }

    this.eventSource = new EventSource('/events');

    this.eventSource.addEventListener('stats', (event) => {
      const stats = JSON.parse(event.data);
      this.updateStats(stats);
    });

    this.eventSource.onerror = () => {
      console.log('SSE connection lost, reconnecting...');
    };
  },

  startPolling() {
    // Fallback polling for pages that need updates
    setInterval(() => {
      if (this.currentPage === 'packets') {
        this.fetchPackets();
      } else if (this.currentPage === 'targets') {
        this.fetchTargets();
      }
      this.fetchSweepStatus();
    }, 5000);
    // Initial sweep fetch
    this.fetchSweepStatus();
  },

  updateStats(stats) {
    const elements = {
      'stat-total-packets': stats.total_packets,
      'stat-packets-hour': stats.packets_last_hour,
      'stat-targets': stats.active_targets,
      'stat-workers': stats.active_workers
    };

    for (const [id, value] of Object.entries(elements)) {
      const el = document.getElementById(id);
      if (el) el.textContent = value;
    }
  },

  async fetchAPI(endpoint) {
    const response = await fetch(`/api/v1${endpoint}`);
    return response.json();
  },

  async fetchSweepStatus() {
    try {
      const data = await this.fetchAPI('/sweep');
      this.sweepData = data;
      const el = document.getElementById('sweep-status');
      if (el) {
        if (!data.enabled || data.backend !== 'semtech-hal') {
          el.innerHTML = '<span class="badge badge-secondary">Sweep Off</span>';
        } else if (!data.backend_active) {
          el.innerHTML = '<span class="badge badge-warning">HAL Not Running</span>';
        } else {
          const bands = data.sub_bands || [];
          const hits = data.band_hits || [];
          const locked = data.locked_band || 0;
          const bandIndicators = bands.map((b, i) => {
            let cls = 'badge-secondary';
            if (locked === b) cls = 'badge-danger';
            else if (b === data.current_subband) cls = 'badge-primary';
            const count = hits[i] || 0;
            return `<span class="badge ${cls}">SB${b}${count > 0 ? ' ('+count+')' : ''}</span>`;
          }).join(' ');
          const modeLabel = locked > 0
            ? `<span class="badge badge-danger">LOCKED SB${locked}</span>`
            : `<span class="badge badge-primary">Sweeping</span>`;
          el.innerHTML = `${modeLabel} ${bandIndicators}`;
        }
      }
    } catch (e) {
      // Sweep endpoint may not exist if backend is UDP-only
    }
  },

  async fetchPackets() {
    const data = await this.fetchAPI('/packets?limit=50');
    this.render('packets', data);
  },

  async fetchTargets() {
    const data = await this.fetchAPI('/targets');
    this.render('targets', data);
  },

  bindEvents() {
    // Handle button clicks
    document.querySelectorAll('[data-action]').forEach(el => {
      el.addEventListener('click', (e) => {
        const action = e.target.dataset.action;
        const id = e.target.dataset.id;
        this.handleAction(action, id);
      });
    });
  },

  async handleAction(action, id) {
    switch (action) {
      case 'ignore-target':
        await this.fetchAPI(`/targets/${id}/ignore`, { method: 'POST' });
        this.fetchTargets();
        break;
      case 'assign-target':
        const workerId = prompt('Enter worker ID:');
        if (workerId) {
          await this.fetchAPI(`/targets/${id}/assign`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ worker_id: workerId, task_type: 'follow_target' })
          });
        }
        break;
      case 'cancel-task':
        await this.fetchAPI(`/tasks/${id}/cancel`, { method: 'POST' });
        break;
    }
  },

  getPageTemplate(page, data) {
    switch (page) {
      case 'index':
        return this.indexTemplate(data);
      case 'packets':
        return this.packetsTemplate(data);
      case 'targets':
        return this.targetsTemplate(data);
      case 'workers':
        return this.workersTemplate(data);
      case 'tasks':
        return this.tasksTemplate(data);
      case 'status':
        return this.statusTemplate(data);
      default:
        return '<p>Page not found</p>';
    }
  },

  indexTemplate(data) {
    return `
      <h1>Dashboard</h1>
      <div class="grid grid-4">
        <div class="card stat-card">
          <div class="stat-value" id="stat-total-packets">0</div>
          <div class="stat-label">Total Packets</div>
        </div>
        <div class="card stat-card">
          <div class="stat-value" id="stat-packets-hour">0</div>
          <div class="stat-label">Packets (1h)</div>
        </div>
        <div class="card stat-card">
          <div class="stat-value" id="stat-targets">0</div>
          <div class="stat-label">Active Targets</div>
        </div>
        <div class="card stat-card">
          <div class="stat-value" id="stat-workers">0</div>
          <div class="stat-label">Online Workers</div>
        </div>
      </div>

      <div class="card">
        <div class="card-header">
          <h3>Frequency Sweep</h3>
        </div>
        <div id="sweep-status"><span class="badge badge-secondary">Loading...</span></div>
      </div>

      <div class="grid grid-2">
        <div class="card">
          <div class="card-header">
            <h3>Recent Packets</h3>
            <a href="/packets" class="btn btn-secondary btn-sm">View All</a>
          </div>
          <div class="live-indicator">
            <span class="live-dot"></span>
            <span>Live</span>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <h3>Top Targets</h3>
            <a href="/targets" class="btn btn-secondary btn-sm">View All</a>
          </div>
          <p>Targets will appear here...</p>
        </div>
      </div>
    `;
  },

  packetsTemplate(data) {
    const packets = data.packets || [];
    return `
      <h1><span class="live-indicator"><span class="live-dot"></span>Live Packets</span></h1>
      <div class="card">
        <table>
          <thead>
            <tr>
              <th>Time</th>
              <th>Gateway</th>
              <th>Frequency</th>
              <th>SF</th>
              <th>BW</th>
              <th>RSSI</th>
              <th>SNR</th>
              <th>MType</th>
              <th>DevAddr</th>
              <th>Size</th>
            </tr>
          </thead>
          <tbody>
            ${packets.map(p => `
              <tr class="packet-row">
                <td>${new Date(p.timestamp).toLocaleTimeString()}</td>
                <td>${p.gateway_id}</td>
                <td class="frequency">${(p.frequency_hz / 1e6).toFixed(3)} MHz</td>
                <td>SF${p.spreading_factor}</td>
                <td>${p.bandwidth_hz / 1000} kHz</td>
                <td class="${this.rssiClass(p.rssi)}">${p.rssi} dBm</td>
                <td>${p.snr.toFixed(1)} dB</td>
                <td>${p.lorawan_mtype || '-'}</td>
                <td><code>${p.lorawan_dev_addr || p.lorawan_dev_eui || '-'}</code></td>
                <td>${p.raw_payload ? Math.ceil(p.raw_payload.length * 3 / 4) : 0}B</td>
              </tr>
            `).join('')}
          </tbody>
        </table>
      </div>
    `;
  },

  targetsTemplate(data) {
    const targets = data.targets || [];
    return `
      <h1>Detected Targets</h1>
      <div class="card">
        <table>
          <thead>
            <tr>
              <th>Target ID</th>
              <th>Label</th>
              <th>Score</th>
              <th>Frequency</th>
              <th>SF</th>
              <th>Packets</th>
              <th>Last Seen</th>
              <th>Actions</th>
            </tr>
          </thead>
          <tbody>
            ${targets.map(t => `
              <tr>
                <td><code>${t.target_id}</code></td>
                <td><span class="badge badge-primary">${t.label}</span></td>
                <td><strong>${t.score}</strong></td>
                <td class="frequency">${(t.frequency_hz / 1e6).toFixed(3)} MHz</td>
                <td>SF${t.spreading_factor}</td>
                <td>${t.packet_count}</td>
                <td>${this.formatTime(t.last_seen)}</td>
                <td>
                  <button class="btn btn-sm btn-primary" data-action="assign-target" data-id="${t.target_id}">Assign</button>
                  <button class="btn btn-sm btn-secondary" data-action="ignore-target" data-id="${t.target_id}">Ignore</button>
                </td>
              </tr>
            `).join('')}
          </tbody>
        </table>
      </div>
    `;
  },

  workersTemplate(data) {
    const workers = data.workers || [];
    return `
      <h1>Workers</h1>
      <div class="card">
        <table>
          <thead>
            <tr>
              <th>Worker</th>
              <th>Status</th>
              <th>Capabilities</th>
              <th>Bands</th>
              <th>Tasks</th>
              <th>Last Heartbeat</th>
            </tr>
          </thead>
          <tbody>
            ${workers.map(w => `
              <tr>
                <td><strong>${w.name}</strong><br><code>${w.worker_id}</code></td>
                <td>
                  <div class="worker-status">
                    <span class="status-dot status-${w.status}"></span>
                    ${w.status}
                  </div>
                </td>
                <td>${w.capabilities.map(c => `<span class="badge">${c}</span>`).join(' ')}</td>
                <td>${w.bands_supported.join(', ')}</td>
                <td>${w.current_tasks}/${w.max_concurrent_tasks}</td>
                <td>${this.formatTime(w.last_heartbeat)}</td>
              </tr>
            `).join('')}
          </tbody>
        </table>
      </div>
    `;
  },

  tasksTemplate(data) {
    const tasks = data.tasks || [];
    return `
      <h1>Tasks</h1>
      <div class="card">
        <table>
          <thead>
            <tr>
              <th>Task ID</th>
              <th>Type</th>
              <th>Target</th>
              <th>Worker</th>
              <th>Status</th>
              <th>Created</th>
              <th>Actions</th>
            </tr>
          </thead>
          <tbody>
            ${tasks.map(t => `
              <tr>
                <td><code>${t.task_id}</code></td>
                <td><span class="badge badge-primary">${t.type}</span></td>
                <td>${t.target_id || '-'}</td>
                <td>${t.worker_id || '-'}</td>
                <td><span class="badge badge-${this.statusBadge(t.status)}">${t.status}</span></td>
                <td>${this.formatTime(t.created_at)}</td>
                <td>
                  ${t.status === 'running' ? `<button class="btn btn-sm btn-danger" data-action="cancel-task" data-id="${t.task_id}">Cancel</button>` : ''}
                </td>
              </tr>
            `).join('')}
          </tbody>
        </table>
      </div>
    `;
  },

  statusTemplate(data) {
    const stats = data.stats || {};
    return `
      <h1>System Status</h1>
      <div class="card">
        <h3>Database Statistics</h3>
        <pre>${JSON.stringify(stats, null, 2)}</pre>
      </div>
    `;
  },

  rssiClass(rssi) {
    if (rssi > -60) return 'rssi-good';
    if (rssi > -80) return 'rssi-medium';
    return 'rssi-bad';
  },

  statusBadge(status) {
    const map = {
      'pending': 'warning',
      'running': 'primary',
      'completed': 'success',
      'failed': 'danger'
    };
    return map[status] || 'secondary';
  },

  formatTime(timestamp) {
    if (!timestamp) return '-';
    const date = new Date(timestamp);
    return date.toLocaleTimeString();
  }
};

// Initialize on load
document.addEventListener('DOMContentLoaded', () => App.init());
