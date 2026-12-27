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
      }
    }, 5000);
    // The radio changes sub-band every few seconds, so its indicator is
    // refreshed every second.
    setInterval(() => this.fetchSweepStatus(), 1000);
    this.fetchSweepStatus();
    setInterval(() => this.fetchCoverage(), 30000);
    this.fetchCoverage();
    document.addEventListener('click', (e) => {
      const btn = e.target.closest('[data-fix-subband]');
      if (btn) this.setFixedSubBand(Number(btn.dataset.fixSubband));
    });
  },

  updateStats(stats) {
    const elements = {
      'stat-total-packets': stats.total_packets,
      'stat-packets-hour': stats.packets_last_hour,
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

  // Time listened on each sub-band and packets per listened hour, which is
  // what makes the sub-bands comparable.
  async fetchCoverage() {
    const el = document.getElementById('sweep-coverage');
    if (!el) return;
    let data;
    try {
      data = await this.fetchAPI('/coverage');
    } catch (e) {
      return;
    }
    if (!data || !data.sub_bands || !data.total_listen_seconds) {
      el.innerHTML = '<p class="sweep-hint">Listening time per sub-band: nothing recorded yet (it is saved once a minute).</p>';
      return;
    }
    const duration = (s) => {
      if (s >= 3600) return (s / 3600).toFixed(1) + ' h';
      if (s >= 60) return (s / 60).toFixed(1) + ' min';
      return Math.round(s) + ' s';
    };
    const rows = data.sub_bands.map((b) => `<tr>
        <td>SB${b.sub_band}</td>
        <td>${duration(b.listen_seconds)}</td>
        <td>${(b.share * 100).toFixed(1)}%</td>
        <td>${b.packets}</td>
        <td>${b.packets_per_hour === null ? '-' : b.packets_per_hour.toFixed(1)}</td>
      </tr>`).join('');
    el.innerHTML = `
      <table class="coverage-table">
        <thead><tr><th>Sub-band</th><th>Listened</th><th>Share of time</th><th>Packets</th><th>Packets per listened hour</th></tr></thead>
        <tbody>${rows}</tbody>
      </table>
      <p class="sweep-hint">Since ${new Date(data.since).toLocaleString()}, ${duration(data.total_listen_seconds)} listened in total.
        <a href="/api/v1/coverage?format=csv">Download hourly CSV</a></p>`;
  },

  // Keeps the radio on one sub-band (1-8) or resumes the sweep (0).
  async setFixedSubBand(subBand) {
    const el = document.getElementById('sweep-status');
    try {
      const response = await fetch('/api/v1/sweep', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ fixed_sub_band: subBand })
      });
      if (!response.ok) {
        const body = await response.json().catch(() => ({}));
        throw new Error(body.error || ('HTTP ' + response.status));
      }
    } catch (e) {
      if (el) el.innerHTML = '<span class="badge badge-warning">Could not change sub-band: ' + e.message + '</span>';
      return;
    }
    this.fetchSweepStatus();
  },

  async fetchSweepStatus() {
    try {
      const data = await this.fetchAPI('/sweep');
      this.sweepData = data;
      const el = document.getElementById('sweep-status');
      if (el) {
        if (!data.backend_active && data.backend !== 'semtech-hal') {
          el.innerHTML = '<span class="badge badge-secondary">Sweep Off</span>';
        } else if (!data.backend_active) {
          el.innerHTML = '<span class="badge badge-warning">HAL Not Running</span>';
        } else {
          const bands = data.sub_bands || [];
          const hits = data.band_hits || [];
          const locked = data.locked_band || 0;
          const fixed = data.fixed_sub_band || 0;
          const all = [1, 2, 3, 4, 5, 6, 7, 8];
          const bandIndicators = all.map((b) => {
            let cls = 'badge-secondary';
            if (locked === b || fixed === b) cls = 'badge-danger';
            else if (b === data.current_subband) cls = 'badge-primary';
            const count = hits[b - 1] || 0;
            return `<button type="button" class="badge ${cls} sweep-band" data-fix-subband="${b}" title="Stay on sub-band ${b}">SB${b}${count > 0 ? ' ('+count+')' : ''}</button>`;
          }).join(' ');
          let modeLabel = `<span class="badge badge-primary">Sweeping</span>`;
          if (locked > 0) modeLabel = `<span class="badge badge-danger">LOCKED SB${locked}</span>`;
          if (fixed > 0) modeLabel = `<span class="badge badge-danger">FIXED SB${fixed}</span>`;
          const resume = fixed > 0
            ? ` <button type="button" class="badge badge-primary sweep-band" data-fix-subband="0">Sweep all</button>`
            : ` <span class="sweep-hint">click a sub-band to stay on it</span>`;
          el.innerHTML = `${modeLabel} ${bandIndicators}${resume}`;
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
          <div class="stat-value" id="stat-devices">-</div>
          <div class="stat-label">Devices</div>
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
        <div id="sweep-coverage"></div>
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
            <h3>Findings</h3>
            <a href="/findings" class="btn btn-secondary btn-sm">View All</a>
          </div>
          <div id="dash-findings">Loading...</div>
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
              <tr class="packet-row clickable" data-packet="${p.event_id}" title="Show full packet">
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
