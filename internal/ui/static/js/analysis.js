// Devices, findings and packet detail views. Extends App from app.js.

(function () {
  const esc = (v) => String(v === null || v === undefined ? '' : v).replace(/[&<>"']/g,
    (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  const fmtTime = (t) => (t ? new Date(t).toLocaleString() : '-');
  const fmtDuration = (s) => {
    if (!s) return '-';
    if (s < 120) return s.toFixed(0) + ' s';
    if (s < 7200) return (s / 60).toFixed(1) + ' min';
    if (s < 172800) return (s / 3600).toFixed(1) + ' h';
    return (s / 86400).toFixed(1) + ' d';
  };
  const categoryBadge = { regulatory: 'danger', lorawan: 'warning', hygiene: 'primary' };
  const fieldColors = ['#f59e0b', '#38bdf8', '#a78bfa', '#34d399', '#f472b6', '#facc15', '#fb7185', '#94a3b8'];
  const pageSize = 100;
  // A channel key below zero is a frequency in kHz that is off the channel plan.
  const chanLabel = (c) => (c < 0 ? (-c / 1000).toFixed(1) + ' MHz' : 'ch ' + c);
  const activationLabel = {
    otaa: 'OTAA (join seen)',
    abp_likely: 'ABP likely',
    unknown: 'unknown',
  };
  const activationHelp = {
    otaa: 'This device sent Join-Requests, which only an OTAA device does.',
    abp_likely: 'The frame counter restarted near 0 while the DevAddr stayed the same, which is what a reset of an ABP device looks like (LoRaWAN 1.0.2 section 4.3.1.5). Not proof: a network may give an OTAA device the same DevAddr again.',
    unknown: 'Only data frames were heard. They look the same for OTAA and ABP, and a DevAddr cannot be tied to a Join-Request without the device keys.',
  };
  // Shows what went wrong in place of a page that would otherwise stay on "Loading...".
  const guarded = (bodyId, load) => load().catch((err) => {
    const el = document.getElementById(bodyId);
    if (el) el.textContent = 'Could not load this page: ' + (err && err.message ? err.message : err) + '. Reload to try again.';
  });
  const copyText = (text) => {
    // navigator.clipboard only exists on https and localhost.
    if (navigator.clipboard && window.isSecureContext) return navigator.clipboard.writeText(text);
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand('copy'); } finally { ta.remove(); }
    return Promise.resolve();
  };

  const baseTemplate = App.getPageTemplate.bind(App);

  Object.assign(App, {
    devQuery: { q: '', activation: '', rule: '', sort: 'findings', offset: 0 },
    devRequest: 0,
    rules: [],

    getPageTemplate(page, data) {
      switch (page) {
        case 'index':
          setTimeout(() => guarded('dash-findings', () => this.loadDashboard()), 0);
          return baseTemplate(page, data);
        case 'devices':
          setTimeout(() => guarded('dev-note', () => this.loadDevices(true)), 0);
          return this.devicesTemplate();
        case 'device':
          setTimeout(() => guarded('device-body', () => this.loadDevice(data.id)), 0);
          return '<h1>Device</h1><div class="card" id="device-body">Loading...</div>';
        case 'other':
          setTimeout(() => guarded('other-body', () => this.loadOther()), 0);
          return '<h1>Other traffic</h1><div id="other-body" class="card">Loading...</div>';
        case 'othergroup':
          setTimeout(() => guarded('other-body', () => this.loadOtherGroup(data.id)), 0);
          return '<h1>Other traffic</h1><div id="other-body" class="card">Loading...</div>';
        case 'findings':
          setTimeout(() => guarded('findings-body', () => this.loadFindings()), 0);
          return '<h1>Findings</h1><div id="findings-body" class="card">Loading...</div>';
        default:
          return baseTemplate(page, data);
      }
    },

    ruleBadges(rules) {
      return (rules || []).map((r) => {
        const info = this.rules.find((x) => x.rule === r) || {};
        return `<span class="badge badge-${categoryBadge[info.category] || 'primary'}" title="${esc(info.title || r)}">${esc(r)}</span>`;
      }).join(' ');
    },

    async loadRules() {
      if (this.rules.length) return null;
      const o = await this.fetchAPI('/analysis/overview');
      this.rules = o.rules || [];
      return o;
    },

    // ---- dashboard ----

    async loadDashboard() {
      const o = await this.fetchAPI('/analysis/overview');
      this.rules = o.rules || [];
      const devices = document.getElementById('stat-devices');
      const body = document.getElementById('dash-findings');
      if (!devices || !body) return;
      devices.textContent = (o.otaa_devices || 0) + (o.sessions || 0);
      const counts = o.findings_by_rule || {};
      const rows = this.rules.filter((r) => counts[r.rule] && counts[r.rule].devices > 0).map((r) =>
        `<tr class="clickable" data-href="/devices?rule=${encodeURIComponent(r.rule)}"><td>${esc(r.title)}</td><td>${counts[r.rule].devices} device(s)</td></tr>`);
      body.innerHTML = (o.bootstrapping ? '<div class="muted">Still loading stored packets; the numbers are incomplete.</div>' : '')
        + (rows.length ? `<table><tbody>${rows.join('')}</tbody></table>` : '<div class="muted">No rule was seen broken.</div>')
        + `<div class="muted">${o.not_lorawan || 0} frame(s) that are not LoRaWAN in ${o.other_groups || 0} group(s): <a href="/other">Other traffic</a></div>`;
      if (!this.dashTimer) {
        this.dashTimer = setInterval(() => { if (this.currentPage === 'index') this.loadDashboard().catch(() => {}); }, 30000);
      }
    },

    // ---- device list ----

    devicesTemplate() {
      const q = this.devQuery;
      return `
        <h1>Devices</h1>
        <div class="card">
          <div class="toolbar">
            <input id="dev-q" type="search" placeholder="DevEUI, JoinEUI or DevAddr" value="${esc(q.q)}">
            <select id="dev-activation">
              <option value="">OTAA or ABP: all</option>
              <option value="otaa">OTAA (join seen)</option>
              <option value="abp_likely">ABP likely (counter restarted)</option>
              <option value="unknown">Unknown (data frames only)</option>
            </select>
            <select id="dev-rule"><option value="">Any finding or none</option></select>
            <select id="dev-sort">
              <option value="findings">Most findings</option>
              <option value="packets">Most packets</option>
              <option value="last_seen">Last seen</option>
              <option value="first_seen">First seen</option>
            </select>
            <span id="dev-count" class="muted"></span>
            <a class="btn btn-secondary btn-sm" id="dev-csv" href="/api/v1/devices?format=csv">Download CSV</a>
          </div>
          <div id="dev-note" class="muted"></div>
          <table>
            <thead><tr>
              <th>Device</th><th>Activation</th><th>Packets</th><th>Channels</th><th>Busiest ch.</th>
              <th>RSSI</th><th>Median join gap</th><th>Last seen</th><th>Findings</th>
            </tr></thead>
            <tbody id="dev-rows"><tr><td colspan="9">Loading...</td></tr></tbody>
          </table>
          <div class="toolbar">
            <button class="btn btn-secondary btn-sm" id="dev-prev">Previous</button>
            <button class="btn btn-secondary btn-sm" id="dev-next">Next</button>
          </div>
        </div>`;
    },

    async loadDevices(first) {
      const q = this.devQuery;
      if (first) {
        const wanted = new URLSearchParams(location.search);
        if (wanted.get('rule')) q.rule = wanted.get('rule');
        if (wanted.get('activation')) q.activation = wanted.get('activation');
        const o = await this.loadRules();
        const sel = document.getElementById('dev-rule');
        if (!sel) return;
        sel.innerHTML += this.rules.map((r) => `<option value="${esc(r.rule)}">${esc(r.rule)}</option>`).join('');
        document.getElementById('dev-activation').value = q.activation;
        sel.value = q.rule;
        document.getElementById('dev-sort').value = q.sort;
        if (o && o.bootstrapping) {
          document.getElementById('dev-note').textContent = 'Still loading stored packets; the list is incomplete.';
        }
        const reload = () => {
          q.q = document.getElementById('dev-q').value.trim();
          q.activation = document.getElementById('dev-activation').value;
          q.rule = document.getElementById('dev-rule').value;
          q.sort = document.getElementById('dev-sort').value;
          q.offset = 0;
          this.loadDevices(false);
        };
        ['dev-activation', 'dev-rule', 'dev-sort'].forEach((id) => document.getElementById(id).addEventListener('change', reload));
        let timer = null;
        document.getElementById('dev-q').addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(reload, 250); });
        document.getElementById('dev-prev').addEventListener('click', () => { q.offset = Math.max(0, q.offset - pageSize); this.loadDevices(false); });
        document.getElementById('dev-next').addEventListener('click', (e) => { e.target.disabled = true; q.offset += pageSize; this.loadDevices(false); });
      }
      const params = new URLSearchParams({ limit: pageSize, offset: q.offset, sort: q.sort });
      if (q.q) params.set('q', q.q);
      if (q.activation) params.set('activation', q.activation);
      if (q.rule) params.set('rule', q.rule);
      const csv = new URLSearchParams(params);
      csv.delete('limit');
      csv.delete('offset');
      csv.set('format', 'csv');
      document.getElementById('dev-csv').href = '/api/v1/devices?' + csv.toString();
      const request = ++this.devRequest;
      const data = await this.fetchAPI('/devices?' + params.toString());
      const rows = document.getElementById('dev-rows');
      if (!rows || request !== this.devRequest) return; // a newer query was sent meanwhile
      const devices = data.devices || [];
      data.total = data.total || 0;
      rows.innerHTML = devices.map((d) => `
        <tr class="clickable" data-href="/devices/${esc(d.id)}">
          <td><code>${esc(d.dev_eui || d.dev_addr)}</code></td>
          <td title="${esc(activationHelp[d.activation] || '')}">${esc(activationLabel[d.activation] || d.activation)}</td>
          <td>${d.packets}</td>
          <td>${d.channels_used}</td>
          <td>${(d.top_channel_share * 100).toFixed(0)}%</td>
          <td class="${this.rssiClass(d.avg_rssi)}">${d.avg_rssi.toFixed(0)} dBm</td>
          <td>${d.kind === 'otaa' ? fmtDuration(d.median_join_gap_s) : '-'}</td>
          <td>${fmtTime(d.last_seen)}</td>
          <td>${this.ruleBadges(d.finding_rules)}</td>
        </tr>`).join('') || '<tr><td colspan="9">No devices match.</td></tr>';
      const from = devices.length ? q.offset + 1 : 0;
      document.getElementById('dev-count').textContent = `${from}-${q.offset + devices.length} of ${data.total}`;
      document.getElementById('dev-prev').disabled = q.offset === 0;
      document.getElementById('dev-next').disabled = q.offset + devices.length >= data.total;
    },

    // ---- device detail ----

    async loadDevice(id) {
      await this.loadRules();
      const body = document.getElementById('device-body');
      if (!body) return;
      const res = await fetch('/api/v1/devices/' + encodeURIComponent(id));
      if (res.status !== 404 && !res.ok) throw new Error('the server answered ' + res.status);
      if (!res.ok) {
        body.textContent = 'Device not found. It may not have been heard since the last restart finished loading.';
        return;
      }
      const d = await res.json();
      d.findings = d.findings || [];
      d.recent = d.recent || [];
      d.sub_bands = d.sub_bands || [];
      d.channels = d.channels || {};
      d.spreading_factors = d.spreading_factors || {};
      const channels = Object.entries(d.channels).map(([c, n]) => [Number(c), n]).sort((a, b) => a[0] - b[0]);
      const max = Math.max(...channels.map((c) => c[1]), 1);
      const sfs = Object.entries(d.spreading_factors).sort((a, b) => a[0] - b[0]).map(([sf, n]) => `SF${esc(sf)}: ${n}`).join(', ');
      const identity = d.kind === 'otaa'
        ? `<div><span class="muted">DevEUI</span> <code>${esc(d.dev_eui)}</code></div>
           <div><span class="muted">JoinEUI</span> <code>${esc(d.join_eui)}</code></div>`
        : `<div><span class="muted">DevAddr</span> <code>${esc(d.dev_addr)}</code></div>`;
      const joinStats = d.kind === 'otaa'
        ? `<div class="stat-card"><div class="stat-value">${d.joins}</div><div class="stat-label">Join-Requests heard</div></div>
           <div class="stat-card"><div class="stat-value">${fmtDuration(d.median_join_gap_s)}</div><div class="stat-label">Median gap between joins</div></div>
           <div class="stat-card"><div class="stat-value">${d.nonce_reuse || 0}</div><div class="stat-label">DevNonce reuses (${d.distinct_nonces} distinct)</div></div>`
        : `<div class="stat-card"><div class="stat-value">${d.packets}</div><div class="stat-label">Frames heard</div></div>
           <div class="stat-card"><div class="stat-value">${d.fcnt_first || 0} - ${d.fcnt_last || 0}</div><div class="stat-label">First and last FCnt heard</div></div>
           <div class="stat-card"><div class="stat-value">${d.fcnt_resets || 0}</div><div class="stat-label">FCnt went backwards</div></div>`;
      body.outerHTML = `
        <div class="card">
          ${identity}
          <div><span class="muted">Activation</span> ${esc(activationLabel[d.activation] || d.activation)}
            <span class="muted">- ${esc(activationHelp[d.activation] || '')}</span></div>
          <div class="muted">First seen ${fmtTime(d.first_seen)}, last seen ${fmtTime(d.last_seen)}.</div>
          <div class="toolbar">
            <a class="btn btn-secondary btn-sm" href="/api/v1/devices/${encodeURIComponent(d.id)}/packets">Download all packets (CSV)</a>
            <a class="btn btn-secondary btn-sm" href="/api/v1/findings?format=csv&amp;device=${encodeURIComponent(d.id)}">Download findings (CSV)</a>
          </div>
        </div>
        <div class="grid grid-4">
          ${joinStats}
          <div class="stat-card"><div class="stat-value">${(d.airtime_ms / 1000).toFixed(1)} s</div><div class="stat-label">Total time on air heard</div></div>
        </div>
        <div class="card">
          <div class="card-header"><h2>Findings</h2></div>
          ${d.findings.length ? `<table><thead><tr><th>Rule</th><th>What was seen</th><th>Times</th><th>Source of the limit</th><th>Evidence</th></tr></thead><tbody>
            ${d.findings.map((f) => `<tr>
              <td>${this.ruleBadges([f.rule])}<div class="muted">${esc(f.title)}</div></td>
              <td>${esc(f.detail)}</td><td>${f.count}</td>
              <td class="muted">${f.references.map(esc).join('<br>')}</td>
              <td>${f.evidence.map((e, i) => `<a href="#" data-packet="${esc(e)}">packet ${i + 1}</a>`).join(' ')}</td>
            </tr>`).join('')}</tbody></table>` : '<div class="muted">No rule was seen broken.</div>'}
        </div>
        <div class="card">
          <div class="card-header"><h2>Channels used</h2>
            <span class="muted">${d.channels_used} channel(s), sub-band(s) ${d.sub_bands.join(', ') || '-'}; ${esc(sfs)}</span></div>
          <div class="muted">The gateway hears one sub-band (8 channels) at a time, so a device that hops over all 64 channels shows up on few of them.</div>
          <div class="chan-hist">
            ${channels.map(([c, n]) => `<div class="chan-row"><span class="chan-label">${chanLabel(c)}</span>
              <span class="chan-bar" style="width:${(n / max * 70).toFixed(1)}%"></span><span class="muted">${n}</span></div>`).join('')}
          </div>
        </div>
        <div class="card">
          <div class="card-header"><h2>Last ${d.recent.length} packets</h2></div>
          <table><thead><tr><th>Time</th><th>Type</th><th>Channel</th><th>SF</th><th>RSSI</th><th>SNR</th><th>Size</th><th>On air</th><th>${d.kind === 'otaa' ? 'DevNonce' : 'FCnt'}</th></tr></thead>
          <tbody>${d.recent.slice().reverse().map((p) => `
            <tr class="clickable" data-packet="${esc(p.event_id)}" title="Show full packet">
              <td>${fmtTime(p.time)}</td><td>${esc(p.mtype)}${p.duplicate ? ' <span class="muted">(duplicate)</span>' : ''}</td>
              <td>${p.channel < 0 ? chanLabel(p.channel) : p.channel}</td><td>SF${p.sf}</td>
              <td class="${this.rssiClass(p.rssi)}">${p.rssi} dBm</td><td>${p.snr.toFixed(1)} dB</td>
              <td>${p.size} B</td><td class="${p.airtime_ms > 400 ? 'rssi-bad' : ''}">${p.airtime_ms.toFixed(0)} ms</td><td>${p.counter}</td>
            </tr>`).join('')}</tbody></table>
        </div>`;
      document.querySelector('h1').innerHTML = `Device <code>${esc(d.dev_eui || d.dev_addr)}</code>`;
    },

    // ---- findings ----

    async loadFindings(rule) {
      const o = await this.fetchAPI('/analysis/overview');
      this.rules = o.rules || [];
      const params = new URLSearchParams({ limit: 200 });
      if (rule) params.set('rule', rule);
      const data = await this.fetchAPI('/findings?' + params.toString());
      data.findings = data.findings || [];
      data.total = data.total || 0;
      const body = document.getElementById('findings-body');
      if (!body) return;
      const counts = o.findings_by_rule || {};
      body.className = '';
      body.innerHTML = `
        ${o.bootstrapping ? '<div class="card muted">Still loading stored packets; the numbers are incomplete.</div>' : ''}
        <div class="card">
          <div class="muted">${o.packets} packets, ${o.crc_ok} with a valid CRC. ${o.otaa_devices} devices seen joining, ${o.sessions} device addresses seen sending data.
            ${o.packets_over_400ms} valid packets were longer than 400 ms on air.
            A receiver cannot measure transmit power, so power limits are not checked.</div>
        </div>
        <div class="card">
          <div class="card-header"><h2>Rules</h2><a class="btn btn-secondary btn-sm" href="/api/v1/findings?format=csv">Export all as CSV</a></div>
          <table><thead><tr><th>Rule</th><th>Meaning</th><th>Devices</th><th>Times seen</th><th>Source of the limit</th><th></th></tr></thead><tbody>
          ${this.rules.map((r) => { const c = counts[r.rule] || { devices: 0, occurrences: 0 }; return `<tr>
            <td>${this.ruleBadges([r.rule])}</td><td>${esc(r.title)}</td><td>${c.devices}</td><td>${c.occurrences}</td>
            <td class="muted">${r.references.map(esc).join('<br>')}</td>
            <td><a href="#" data-rule="${esc(r.rule)}">show</a> | <a href="/api/v1/findings?format=csv&amp;rule=${encodeURIComponent(r.rule)}">CSV</a>
              | <a href="/api/v1/devices?format=csv&amp;sort=packets&amp;rule=${encodeURIComponent(r.rule)}">devices CSV</a></td></tr>`; }).join('')}
          </tbody></table>
        </div>
        <div class="card">
          <div class="card-header"><h2>${rule ? esc(rule) : 'All findings'}</h2>
            <span class="muted">showing ${data.findings.length} of ${data.total}${rule ? ' <a href="#" data-rule="">show all</a>' : ''}</span></div>
          <table><thead><tr><th>Device</th><th>Rule</th><th>What was seen</th><th>Times</th><th>Last seen</th><th>Evidence</th></tr></thead><tbody>
          ${data.findings.map((f) => `<tr>
            <td><a href="/devices/${esc(f.device_id)}"><code>${esc(f.device_id.replace(/^(eui|addr)-/, ''))}</code></a></td>
            <td>${this.ruleBadges([f.rule])}</td><td>${esc(f.detail)}</td><td>${f.count}</td><td>${fmtTime(f.last_seen)}</td>
            <td>${f.evidence.map((e, i) => `<a href="#" data-packet="${esc(e)}">${i + 1}</a>`).join(' ')}</td></tr>`).join('') || '<tr><td colspan="6">No findings.</td></tr>'}
          </tbody></table>
        </div>`;
    },

    // ---- traffic that is not LoRaWAN ----

    async loadOther() {
      const data = await this.fetchAPI('/other');
      const groups = data.groups || [];
      const body = document.getElementById('other-body');
      if (!body) return;
      body.className = '';
      body.innerHTML = `
        <div class="card">
          <div class="muted">Frames with a valid CRC that cannot be LoRaWAN: their header bits, length or coding rate break the specification, or the payload is plain text.
            They carry no device identity, so they are grouped by how the payload starts and by modulation. One group can be several transmitters.
            A frame that passes these checks is not proven to be LoRaWAN; that takes the MIC, which needs the device keys.</div>
        </div>
        <div class="card">
          <div class="card-header"><h2>${groups.length} group(s)</h2>
            <a class="btn btn-secondary btn-sm" href="/api/v1/other?format=csv">Download CSV</a></div>
          <table><thead><tr><th>What</th><th>Example</th><th>Modulation</th><th>Packets</th><th>Different payloads</th>
            <th>Length</th><th>Channels</th><th>Median gap</th><th>Last seen</th></tr></thead><tbody>
          ${groups.map((g) => `<tr class="clickable" data-href="/other/${esc(g.id)}">
            <td>${esc(g.label)}</td>
            <td><code>${esc(g.example_text || g.example_hex.slice(0, 32) + (g.example_hex.length > 32 ? '...' : ''))}</code></td>
            <td>SF${g.sf} / ${g.bw / 1000} kHz / ${esc(g.coding_rate)}</td>
            <td>${g.packets}</td><td>${g.distinct_payloads}${g.distinct_capped ? '+' : ''}</td>
            <td>${g.min_length === g.max_length ? g.min_length : g.min_length + '-' + g.max_length} B</td>
            <td>${g.channels_used}</td><td>${fmtDuration(g.median_gap_s)}</td><td>${fmtTime(g.last_seen)}</td>
          </tr>`).join('') || '<tr><td colspan="9">Every frame heard so far could be LoRaWAN.</td></tr>'}
          </tbody></table>
        </div>`;
    },

    async loadOtherGroup(id) {
      const res = await fetch('/api/v1/other/' + encodeURIComponent(id));
      const body = document.getElementById('other-body');
      if (!body) return;
      if (res.status === 404) {
        body.textContent = 'Group not found. It may not have been heard since the last restart finished loading.';
        return;
      }
      if (!res.ok) throw new Error('the server answered ' + res.status);
      const g = await res.json();
      ['reasons', 'structure', 'texts', 'recent', 'sub_bands'].forEach((k) => { g[k] = g[k] || []; });
      g.channels = g.channels || {};
      g.lengths = g.lengths || {};
      const channels = Object.entries(g.channels).map(([c, n]) => [Number(c), n]).sort((a, b) => a[0] - b[0]);
      const max = Math.max(...channels.map((c) => c[1]), 1);
      const lengths = Object.entries(g.lengths).sort((a, b) => b[1] - a[1]).map(([l, n]) => `${l} B: ${n}`).join(', ');
      const entropy = g.entropy_bits === null || g.entropy_bits === undefined
        ? 'Too few bytes heard to say how random the payload is.'
        : `${g.entropy_bits.toFixed(2)} of 8 bits per byte. Near 8 means the bytes look random, as encrypted or compressed data does; text and fixed structures score lower.`;
      body.outerHTML = `
        <div class="card">
          <div><span class="muted">Modulation</span> SF${g.sf} / ${g.bw / 1000} kHz / coding rate ${esc(g.coding_rate)}</div>
          <div><span class="muted">Why this is not LoRaWAN</span></div>
          <ul>${g.reasons.map((r) => `<li>${esc(r)}</li>`).join('')}</ul>
          <div class="muted">First seen ${fmtTime(g.first_seen)}, last seen ${fmtTime(g.last_seen)}. Grouped by content and modulation: this can be more than one transmitter.</div>
          <div class="toolbar">
            <a class="btn btn-secondary btn-sm" href="/api/v1/other/${encodeURIComponent(g.id)}/packets">Download all packets (CSV)</a>
          </div>
        </div>
        <div class="grid grid-4">
          <div class="stat-card"><div class="stat-value">${g.packets}</div><div class="stat-label">Frames heard</div></div>
          <div class="stat-card"><div class="stat-value">${g.distinct_payloads}${g.distinct_capped ? '+' : ''}</div><div class="stat-label">Different payloads</div></div>
          <div class="stat-card"><div class="stat-value">${fmtDuration(g.median_gap_s)}</div><div class="stat-label">Median gap between frames</div></div>
          <div class="stat-card"><div class="stat-value ${g.packets_over_400ms ? 'rssi-bad' : ''}">${g.packets_over_400ms}</div><div class="stat-label">Frames over 400 ms on air (${(g.airtime_ms / 1000).toFixed(1)} s in total)</div></div>
        </div>
        ${g.texts.length ? `<div class="card">
          <div class="card-header"><h2>Text sent</h2><span class="muted">first ${g.texts.length} different payloads</span></div>
          ${g.texts.map((t) => `<div class="hex-dump">${esc(t)}</div>`).join('')}
        </div>` : ''}
        <div class="card">
          <div class="card-header"><h2>Payload structure</h2><span class="muted">${esc(lengths)}</span></div>
          <div class="muted">Per payload length: bytes that were the same in every frame are shown, bytes that changed are "??". ${esc(entropy)}</div>
          ${g.structure.map((st) => `<div class="muted">${st.length} bytes, ${st.packets} frame(s)</div><div class="hex-dump">${esc(st.mask)}</div>`).join('')}
        </div>
        <div class="card">
          <div class="card-header"><h2>Channels used</h2>
            <span class="muted">${g.channels_used} channel(s), sub-band(s) ${g.sub_bands.join(', ') || '-'}; average RSSI ${g.avg_rssi.toFixed(0)} dBm</span></div>
          <div class="chan-hist">
            ${channels.map(([c, n]) => `<div class="chan-row"><span class="chan-label">${chanLabel(c)}</span>
              <span class="chan-bar" style="width:${(n / max * 70).toFixed(1)}%"></span><span class="muted">${n}</span></div>`).join('')}
          </div>
        </div>
        <div class="card">
          <div class="card-header"><h2>Last ${g.recent.length} packets</h2></div>
          <table><thead><tr><th>Time</th><th>Channel</th><th>SF</th><th>RSSI</th><th>SNR</th><th>Size</th><th>On air</th></tr></thead>
          <tbody>${g.recent.slice().reverse().map((p) => `
            <tr class="clickable" data-packet="${esc(p.event_id)}" title="Show full packet">
              <td>${fmtTime(p.time)}</td><td>${p.channel < 0 ? chanLabel(p.channel) : p.channel}</td><td>SF${p.sf}</td>
              <td class="${this.rssiClass(p.rssi)}">${p.rssi} dBm</td><td>${p.snr.toFixed(1)} dB</td>
              <td>${p.size} B</td><td class="${p.airtime_ms > 400 ? 'rssi-bad' : ''}">${p.airtime_ms.toFixed(0)} ms</td>
            </tr>`).join('')}</tbody></table>
        </div>`;
      document.querySelector('h1').innerHTML = `Other traffic: ${esc(g.label)}`;
    },

    // ---- packet detail ----

    async showPacket(id) {
      const res = await fetch('/api/v1/packets/' + encodeURIComponent(id) + '/decode');
      if (!res.ok) return;
      const p = await res.json();
      p.fields = p.fields || [];
      p.not_lorawan = p.not_lorawan || [];
      const hexParts = p.fields.map((f, i) =>
        `<span class="hex-field" style="border-color:${fieldColors[i % fieldColors.length]}" title="${esc(f.name)}">${esc(f.hex.replace(/(..)/g, '$1 ').trim())}</span>`).join(' ');
      const over = p.bandwidth_hz < 250000 && p.airtime_ms > 400;
      let modal = document.getElementById('packet-modal');
      if (!modal) {
        modal = document.createElement('div');
        modal.id = 'packet-modal';
        modal.className = 'modal';
        document.body.appendChild(modal);
      }
      modal.innerHTML = `
        <div class="modal-box">
          <div class="card-header"><h2>Packet</h2><button class="btn btn-secondary btn-sm" data-close="1">Close</button></div>
          <div class="muted">${fmtTime(p.timestamp)} | ${(p.frequency_hz / 1e6).toFixed(3)} MHz
            ${p.channel === null ? '(not a US915 uplink channel)' : `(channel ${p.channel}, sub-band ${p.sub_band})`}
            | SF${p.spreading_factor} / ${p.bandwidth_hz / 1000} kHz / ${esc(p.coding_rate)}${p.data_rate === null ? '' : ' = DR' + p.data_rate}
            | RSSI ${p.rssi} dBm, SNR ${p.snr.toFixed(1)} dB | CRC ${esc(p.crc)}</div>
          <div class="${over ? 'rssi-bad' : 'muted'}">${p.size} bytes, ${p.airtime_ms.toFixed(1)} ms on air${over ? ' - over the 400 ms dwell limit' : ''}
            ${p.max_mac_payload ? `| MACPayload ${Math.max(p.size - 5, 0)} of ${p.max_mac_payload} bytes allowed at this data rate` : ''}</div>
          ${p.crc === 'ok' ? '' : '<div class="rssi-bad">This frame did not pass its CRC, so the fields below may be corrupted.</div>'}
          ${p.not_lorawan.length ? `<div class="rssi-bad">Not a LoRaWAN frame: ${p.not_lorawan.map(esc).join('; ')}.
            The fields below only show what these bytes would mean if it were one.</div>` : ''}
          <h3>Raw (${p.size} bytes)</h3>
          <div class="hex-dump">${hexParts}</div>
          <div class="toolbar">
            <button class="btn btn-secondary btn-sm" data-copy="${esc(p.hex)}">Copy hex</button>
            ${p.device_id ? `<a class="btn btn-secondary btn-sm" href="/devices/${esc(p.device_id)}">Open device</a>` : ''}
            ${p.other_id ? `<a class="btn btn-secondary btn-sm" href="/other/${esc(p.other_id)}">Open its group</a>` : ''}
            <a class="btn btn-secondary btn-sm" href="https://lora-packet.diegocornejo.com/" target="_blank" rel="noopener">Decrypt with keys (lora-packet decoder)</a>
          </div>
          <h3>Fields</h3>
          <table><thead><tr><th>Field</th><th>Bytes on air</th><th>Value</th></tr></thead><tbody>
          ${p.fields.map((f, i) => `<tr>
            <td><span class="hex-field" style="border-color:${fieldColors[i % fieldColors.length]}">${esc(f.name)}</span></td>
            <td><code>${esc(f.hex)}</code></td><td>${esc(f.value)}</td></tr>`).join('')}
          </tbody></table>
        </div>`;
      modal.style.display = 'flex';
    },
  });

  document.addEventListener('click', (e) => {
    const modal = document.getElementById('packet-modal');
    if (modal && (e.target === modal || e.target.dataset.close)) {
      modal.style.display = 'none';
      return;
    }
    if (e.target.dataset && e.target.dataset.copy) {
      copyText(e.target.dataset.copy).then(() => { e.target.textContent = 'Copied'; });
      return;
    }
    if (e.target.dataset && e.target.dataset.rule !== undefined) {
      e.preventDefault();
      App.loadFindings(e.target.dataset.rule);
      return;
    }
    const link = e.target.closest('a[href]');
    if (link && !link.dataset.packet) return; // normal link
    const pkt = e.target.closest('[data-packet]');
    if (pkt) {
      e.preventDefault();
      App.showPacket(pkt.dataset.packet);
      return;
    }
    const row = e.target.closest('[data-href]');
    if (row) window.location.href = row.dataset.href;
  });

  document.addEventListener('keydown', (e) => {
    const modal = document.getElementById('packet-modal');
    if (e.key === 'Escape' && modal) modal.style.display = 'none';
  });
})();
