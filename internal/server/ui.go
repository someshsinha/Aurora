package server

const dashboardHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>AURORA • Zero-Downtime AI Model Rollout Demo</title>
  <link rel="preconnect" href="https://fonts.googleapis.com">
  <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
  <link href="https://fonts.googleapis.com/css2?family=Plus+Jakarta+Sans:wght@400;500;600;700;800&family=JetBrains+Mono:wght@400;600;700&display=swap" rel="stylesheet">
  <style>
    :root {
      --bg: #090d16;
      --card-bg: rgba(17, 24, 39, 0.9);
      --card-border: rgba(255, 255, 255, 0.08);
      --text: #f8fafc;
      --text-muted: #94a3b8;
      --primary: #6366f1;
      --cyan: #06b6d4;
      --emerald: #10b981;
      --amber: #f59e0b;
      --rose: #f43f5e;
    }

    * { box-sizing: border-box; margin: 0; padding: 0; }
    body {
      background: var(--bg);
      background-image: radial-gradient(circle at 10% 10%, rgba(99, 102, 241, 0.15) 0%, transparent 40%),
                        radial-gradient(circle at 90% 90%, rgba(6, 182, 212, 0.1) 0%, transparent 40%);
      color: var(--text);
      font-family: 'Plus Jakarta Sans', sans-serif;
      padding: 24px;
      min-height: 100vh;
    }

    .wrapper {
      max-width: 1200px;
      margin: 0 auto;
      display: flex;
      flex-direction: column;
      gap: 20px;
    }

    /* Top Bar */
    .top-bar {
      display: flex;
      justify-content: space-between;
      align-items: center;
      background: var(--card-bg);
      border: 1px solid var(--card-border);
      border-radius: 14px;
      padding: 16px 24px;
      flex-wrap: wrap;
      gap: 16px;
    }

    .brand h1 {
      font-size: 20px;
      font-weight: 800;
      letter-spacing: -0.5px;
      background: linear-gradient(to right, #fff, #93c5fd);
      -webkit-background-clip: text;
      -webkit-text-fill-color: transparent;
    }

    .brand p { font-size: 13px; color: var(--text-muted); }

    .cluster-pills {
      display: flex;
      gap: 10px;
      align-items: center;
    }

    .pill {
      background: rgba(255, 255, 255, 0.05);
      border: 1px solid var(--card-border);
      padding: 6px 14px;
      border-radius: 20px;
      font-size: 13px;
      display: flex;
      gap: 6px;
      align-items: center;
    }

    .pill-val {
      font-family: 'JetBrains Mono', monospace;
      font-weight: 700;
      color: var(--cyan);
    }

    .btn-reset {
      background: rgba(244, 63, 94, 0.15);
      border: 1px solid rgba(244, 63, 94, 0.4);
      color: #fecdd3;
      padding: 6px 14px;
      border-radius: 8px;
      font-size: 13px;
      font-weight: 600;
      cursor: pointer;
      transition: all 0.2s;
    }
    .btn-reset:hover { background: var(--rose); color: #fff; }

    /* Guided Presentation Storyline Card */
    .storyline-card {
      background: linear-gradient(135deg, rgba(99, 102, 241, 0.12), rgba(6, 182, 212, 0.08));
      border: 1px solid rgba(99, 102, 241, 0.3);
      border-radius: 16px;
      padding: 20px 24px;
      display: flex;
      flex-direction: column;
      gap: 16px;
    }

    .storyline-header {
      display: flex;
      justify-content: space-between;
      align-items: center;
      flex-wrap: wrap;
      gap: 12px;
    }

    .storyline-title {
      font-size: 16px;
      font-weight: 700;
      color: #c7d2fe;
      display: flex;
      align-items: center;
      gap: 8px;
    }

    .stepper-nav {
      display: flex;
      gap: 10px;
    }

    .btn-step {
      padding: 8px 16px;
      border-radius: 8px;
      font-size: 13px;
      font-weight: 600;
      border: 1px solid rgba(255, 255, 255, 0.1);
      background: rgba(255, 255, 255, 0.08);
      color: var(--text);
      cursor: pointer;
      transition: all 0.2s;
    }
    .btn-step:hover { background: rgba(255, 255, 255, 0.2); }
    .btn-step.primary {
      background: var(--primary);
      border-color: var(--primary);
      box-shadow: 0 0 15px rgba(99, 102, 241, 0.4);
    }

    .stepper-progress {
      display: grid;
      grid-template-columns: repeat(4, 1fr);
      gap: 8px;
    }

    .step-item {
      background: rgba(0, 0, 0, 0.3);
      border: 1px solid var(--card-border);
      border-radius: 10px;
      padding: 12px 14px;
      transition: all 0.3s ease;
      cursor: pointer;
    }

    .step-item.active {
      border-color: var(--cyan);
      background: rgba(6, 182, 212, 0.12);
      box-shadow: 0 0 15px rgba(6, 182, 212, 0.2);
    }

    .step-num {
      font-size: 11px;
      font-weight: 700;
      color: var(--text-muted);
      text-transform: uppercase;
      letter-spacing: 0.5px;
    }
    .step-item.active .step-num { color: var(--cyan); }

    .step-name {
      font-size: 13px;
      font-weight: 700;
      margin-top: 2px;
    }

    .step-desc {
      font-size: 12px;
      color: var(--text-muted);
      margin-top: 4px;
      line-height: 1.3;
    }

    /* Explainer banner */
    .narrator-box {
      background: rgba(0, 0, 0, 0.4);
      border-left: 4px solid var(--cyan);
      border-radius: 8px;
      padding: 12px 16px;
      font-size: 14px;
      color: #e2e8f0;
      display: flex;
      align-items: center;
      gap: 12px;
    }

    .narrator-icon { font-size: 20px; }

    /* Main 2-Column Grid */
    .main-grid {
      display: grid;
      grid-template-columns: 1.2fr 0.8fr;
      gap: 20px;
    }
    @media (max-width: 960px) { .main-grid { grid-template-columns: 1fr; } }

    .card {
      background: var(--card-bg);
      border: 1px solid var(--card-border);
      border-radius: 16px;
      padding: 20px;
      display: flex;
      flex-direction: column;
      gap: 16px;
    }

    .card-title-row {
      display: flex;
      justify-content: space-between;
      align-items: center;
    }

    .card-title {
      font-size: 15px;
      font-weight: 700;
      display: flex;
      align-items: center;
      gap: 8px;
    }

    /* Replicas Grid */
    .replicas-grid {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
      gap: 12px;
    }

    .replica-card {
      background: rgba(0, 0, 0, 0.3);
      border: 1px solid var(--card-border);
      border-radius: 12px;
      padding: 14px;
      display: flex;
      flex-direction: column;
      gap: 10px;
      position: relative;
    }

    .replica-card.status-READY { border-top: 3px solid var(--emerald); }
    .replica-card.status-PREPARING { border-top: 3px solid var(--amber); }
    .replica-card.status-FAILED { border-top: 3px solid var(--rose); }

    .rep-header {
      display: flex;
      justify-content: space-between;
      align-items: center;
    }

    .rep-name {
      font-family: 'JetBrains Mono', monospace;
      font-weight: 700;
      font-size: 14px;
    }

    .rep-badge {
      font-size: 11px;
      font-weight: 700;
      padding: 3px 8px;
      border-radius: 6px;
    }

    .badge-READY { background: rgba(16, 185, 129, 0.2); color: #34d399; }
    .badge-PREPARING { background: rgba(245, 158, 11, 0.2); color: #fbbf24; }
    .badge-FAILED { background: rgba(244, 63, 94, 0.2); color: #fb7185; }

    .model-tags {
      display: flex;
      gap: 6px;
      flex-wrap: wrap;
    }

    .tag {
      font-family: 'JetBrains Mono', monospace;
      font-size: 11px;
      padding: 3px 8px;
      border-radius: 4px;
      background: rgba(255, 255, 255, 0.06);
    }
    .tag.serving { background: rgba(16, 185, 129, 0.2); color: #34d399; font-weight: 700; }
    .tag.preparing { background: rgba(245, 158, 11, 0.2); color: #fbbf24; font-weight: 700; }

    /* Coordinator Action Card */
    .coord-box {
      background: rgba(0, 0, 0, 0.25);
      border: 1px solid var(--card-border);
      border-radius: 12px;
      padding: 16px;
      display: flex;
      flex-direction: column;
      gap: 14px;
    }

    .quorum-row {
      display: flex;
      justify-content: space-between;
      align-items: center;
      font-size: 13px;
    }

    .gauge-bg {
      height: 10px;
      background: rgba(255, 255, 255, 0.08);
      border-radius: 5px;
      overflow: hidden;
    }
    .gauge-fill {
      height: 100%;
      background: var(--cyan);
      transition: width 0.3s ease;
    }
    .gauge-fill.full { background: var(--emerald); }

    .action-row {
      display: flex;
      gap: 10px;
    }

    .btn-act {
      flex: 1;
      padding: 12px;
      border-radius: 8px;
      font-size: 13px;
      font-weight: 700;
      border: none;
      background: rgba(255, 255, 255, 0.08);
      color: var(--text-muted);
      cursor: not-allowed;
      transition: all 0.2s;
    }
    .btn-act.enabled {
      background: var(--emerald);
      color: #fff;
      cursor: pointer;
      box-shadow: 0 0 15px rgba(16, 185, 129, 0.4);
    }

    /* Traffic & Requests */
    .traffic-list {
      display: flex;
      flex-direction: column;
      gap: 8px;
      max-height: 280px;
      overflow-y: auto;
    }

    .req-card {
      background: rgba(0, 0, 0, 0.3);
      border: 1px solid var(--card-border);
      border-radius: 8px;
      padding: 10px 14px;
      display: flex;
      justify-content: space-between;
      align-items: center;
      font-size: 13px;
    }

    .req-id {
      font-family: 'JetBrains Mono', monospace;
      font-weight: 700;
      color: var(--cyan);
    }

    .req-meta {
      font-size: 12px;
      color: var(--text-muted);
    }

    .btn-send-req {
      padding: 8px 14px;
      background: var(--primary);
      border: none;
      border-radius: 8px;
      color: #fff;
      font-size: 13px;
      font-weight: 600;
      cursor: pointer;
    }
    .btn-send-req:hover { box-shadow: 0 0 15px rgba(99, 102, 241, 0.4); }

    /* Event Logs */
    .log-box {
      background: #050811;
      border: 1px solid var(--card-border);
      border-radius: 10px;
      padding: 12px;
      font-family: 'JetBrains Mono', monospace;
      font-size: 11px;
      color: #94a3b8;
      max-height: 200px;
      overflow-y: auto;
      display: flex;
      flex-direction: column-reverse;
      gap: 4px;
    }
  </style>
</head>
<body>
  <div class="wrapper">
    <!-- Top Bar -->
    <div class="top-bar">
      <div class="brand">
        <h1>AURORA CONTROL PLANE</h1>
        <p>Zero-Downtime Distributed AI Model Rollouts & Version-Fenced Routing</p>
      </div>
      <div class="cluster-pills">
        <div class="pill">Active Model: <span class="pill-val" id="top-active-ver">v1</span></div>
        <div class="pill">Epoch: <span class="pill-val" id="top-epoch">1</span></div>
        <div class="pill">Quorum: <span class="pill-val" id="top-quorum">Q=2/3</span></div>
        <button class="btn-reset" onclick="resetCluster()">🔄 Reset</button>
      </div>
    </div>

    <!-- Interactive Stepper Storyline -->
    <div class="storyline-card">
      <div class="storyline-header">
        <div class="storyline-title">🎯 Live Presentation Storyline (Step-by-Step)</div>
        <div class="stepper-nav">
          <button class="btn-step" onclick="prevStep()">◀ Previous</button>
          <button class="btn-step primary" onclick="nextStep()" id="btn-next-step">Next Step ▶</button>
          <button class="btn-step" onclick="autoPlayDemo()" id="btn-autoplay">▶ Auto-Play Demo</button>
        </div>
      </div>

      <div class="stepper-progress">
        <div class="step-item active" id="step-tab-1" onclick="jumpToStep(1)">
          <div class="step-num">Step 1</div>
          <div class="step-name">Normal Serving</div>
          <div class="step-desc">All nodes serve v1 (Epoch 1). Pre-activation requests admitted.</div>
        </div>
        <div class="step-item" id="step-tab-2" onclick="jumpToStep(2)">
          <div class="step-num">Step 2</div>
          <div class="step-name">Rollout v2 (1/3 Ready)</div>
          <div class="step-desc">Node A is ready. Sub-quorum activation is BLOCKED.</div>
        </div>
        <div class="step-item" id="step-tab-3" onclick="jumpToStep(3)">
          <div class="step-num">Step 3</div>
          <div class="step-name">Quorum Met (2/3 Ready)</div>
          <div class="step-desc">Node B is ready. Quorum gate unlocks activation.</div>
        </div>
        <div class="step-item" id="step-tab-4" onclick="jumpToStep(4)">
          <div class="step-num">Step 4</div>
          <div class="step-name">Activated & Fenced</div>
          <div class="step-desc">Active model becomes v2. In-flight requests complete on v1.</div>
        </div>
      </div>

      <div class="narrator-box">
        <span class="narrator-icon" id="narrator-icon">💡</span>
        <span id="narrator-text"><b>Step 1: Normal Operation.</b> Cluster is serving model v1 on all 3 GPU nodes. Click "Next Step" or "+ Send Request" to see it in action.</span>
      </div>
    </div>

    <!-- Main Grid -->
    <div class="main-grid">
      <!-- Left: Replicas & Coordinator -->
      <div class="card">
        <div class="card-title-row">
          <div class="card-title">🖥️ GPU Worker Replicas (Cluster Size N=3)</div>
        </div>

        <div class="replicas-grid" id="replicas-grid">
          <!-- Dynamically populated -->
        </div>

        <!-- Coordinator Box -->
        <div class="coord-box">
          <div class="card-title-row">
            <span style="font-weight: 700; font-size: 14px;">🎯 Deployment Coordinator & Quorum Gate</span>
            <span id="coord-status-badge" style="font-size: 12px; color: var(--text-muted);">No rollout in progress</span>
          </div>

          <div>
            <div class="quorum-row">
              <span>Readiness Quorum (Need 2/3 Nodes)</span>
              <span id="coord-quorum-count" style="font-weight: 700;">0 / 2 Ready</span>
            </div>
            <div class="gauge-bg" style="margin-top: 6px;">
              <div class="gauge-fill" id="coord-gauge-fill" style="width: 0%;"></div>
            </div>
          </div>

          <div class="action-row">
            <button class="btn-act" id="btn-activate-ui" onclick="activateCurrent()">
              🔒 Activate Model (Sub-Quorum Locked)
            </button>
          </div>
        </div>
      </div>

      <!-- Right: Traffic & Logs -->
      <div style="display: flex; flex-direction: column; gap: 20px;">
        <!-- Traffic Box -->
        <div class="card">
          <div class="card-title-row">
            <div class="card-title">⚡ Version-Fenced Request Traffic</div>
            <button class="btn-send-req" onclick="admitAndExecute()">+ Send Prompt</button>
          </div>

          <div class="traffic-list" id="traffic-list">
            <!-- Dynamically populated -->
          </div>
        </div>

        <!-- Event Log -->
        <div class="card">
          <div class="card-title">📜 Real-time Transition Log</div>
          <div class="log-box" id="log-box">
            <!-- Dynamically populated -->
          </div>
        </div>
      </div>
    </div>
  </div>

  <script>
    var state = null;
    var currentStep = 1;
    var reqCount = 1;

    function fetchState() {
      fetch('/api/state')
        .then(function(r) { return r.json(); })
        .then(function(d) {
          state = d;
          render();
        });
    }

    function render() {
      if (!state) return;

      document.getElementById('top-active-ver').innerText = state.active_version;
      document.getElementById('top-epoch').innerText = state.activation_epoch;
      document.getElementById('top-quorum').innerText = 'Q=' + state.required_quorum + '/' + state.cluster_size;

      var dep = state.deployment;
      var readyCount = state.current_quorum;
      var reqQuorum = state.required_quorum;
      var pct = Math.min(100, Math.round((readyCount / state.cluster_size) * 100));

      var gauge = document.getElementById('coord-gauge-fill');
      gauge.style.width = pct + '%';
      if (readyCount >= reqQuorum) gauge.classList.add('full');
      else gauge.classList.remove('full');

      document.getElementById('coord-quorum-count').innerText = readyCount + ' / ' + reqQuorum + ' Nodes Ready';

      var btnAct = document.getElementById('btn-activate-ui');
      var statusBadge = document.getElementById('coord-status-badge');

      if (dep && dep.state !== 'ACTIVE' && dep.state !== 'ABORTED') {
        statusBadge.innerText = 'Rollout: ' + dep.old_version + ' ➔ ' + dep.new_version + ' (' + dep.state + ')';
        if (state.can_activate) {
          btnAct.classList.add('enabled');
          btnAct.innerHTML = '🚀 Quorum Reached! ACTIVATE ' + dep.new_version;
          btnAct.onclick = function() { activateTarget(dep.new_version); };
        } else {
          btnAct.classList.remove('enabled');
          btnAct.innerHTML = '🔒 Sub-Quorum Locked (Need ' + (reqQuorum - readyCount) + ' more node)';
          btnAct.onclick = function() { activateTarget(dep.new_version); };
        }
      } else {
        btnAct.classList.remove('enabled');
        btnAct.innerHTML = '🔒 No Active Rollout Pending';
        if (dep && dep.state === 'ACTIVE') {
          statusBadge.innerText = 'Rollout ' + dep.id + ' active on ' + dep.new_version;
        } else {
          statusBadge.innerText = 'Cluster healthy on ' + state.active_version;
        }
      }

      // Replicas
      var repGrid = document.getElementById('replicas-grid');
      var rHTML = '';
      for (var i = 0; i < state.replicas.length; i++) {
        var rep = state.replicas[i];
        rHTML += '<div class="replica-card status-' + rep.readiness + '">' +
          '<div class="rep-header">' +
            '<span class="rep-name">' + rep.id + '</span>' +
            '<span class="rep-badge badge-' + rep.readiness + '">' + rep.readiness + '</span>' +
          '</div>' +
          '<div class="model-tags">' +
            '<span class="tag serving">Active Serving: ' + rep.loaded_version + '</span>' +
            (rep.prepared_version && rep.prepared_version !== rep.loaded_version ? '<span class="tag preparing">Prepared: ' + rep.prepared_version + '</span>' : '') +
          '</div>' +
        '</div>';
      }
      repGrid.innerHTML = rHTML;

      // Traffic
      var tList = document.getElementById('traffic-list');
      if (!state.requests || state.requests.length === 0) {
        tList.innerHTML = '<div style="color: var(--text-muted); font-size: 13px; text-align: center; padding: 20px;">No prompts sent yet. Click "+ Send Prompt" to simulate traffic.</div>';
      } else {
        var tHTML = '';
        for (var j = state.requests.length - 1; j >= 0; j--) {
          var req = state.requests[j];
          var res = state.results[req.request_id];
          tHTML += '<div class="req-card">' +
            '<div>' +
              '<span class="req-id">' + req.request_id + '</span>' +
              '<span class="req-meta" style="margin-left: 8px;">Bound to <b>' + req.assigned_version + '</b> (Node: ' + req.selected_replica_id + ')</span>' +
            '</div>' +
            '<div>' +
              (res ? '<span style="color: var(--emerald); font-size: 12px; font-weight: 700;">✓ Epoch ' + req.admission_epoch + ' (Success)</span>' : '<span style="color: var(--amber);">In-Flight...</span>') +
            '</div>' +
          '</div>';
        }
        tList.innerHTML = tHTML;
      }

      // Logs
      var logBox = document.getElementById('log-box');
      var lHTML = '';
      for (var k = state.logs.length - 1; k >= 0; k--) {
        lHTML += '<div>' + state.logs[k] + '</div>';
      }
      logBox.innerHTML = lHTML;
    }

    function setNarrator(icon, text) {
      document.getElementById('narrator-icon').innerText = icon;
      document.getElementById('narrator-text').innerHTML = text;
    }

    function updateStepTabs(step) {
      currentStep = step;
      for (var i = 1; i <= 4; i++) {
        var tab = document.getElementById('step-tab-' + i);
        if (i === step) tab.classList.add('active');
        else tab.classList.remove('active');
      }
    }

    function sleep(ms) {
      return new Promise(function(res) { setTimeout(res, ms); });
    }

    function resetCluster() {
      fetch('/api/reset', { method: 'POST' }).then(function() {
        reqCount = 1;
        updateStepTabs(1);
        setNarrator('💡', '<b>Step 1: Normal Operation.</b> Cluster is serving model v1 on all 3 GPU nodes. Click "Next Step" to start the demonstration.');
        fetchState();
      });
    }

    function jumpToStep(step) {
      if (step === 1) {
        resetCluster();
      } else if (step === 2) {
        resetCluster();
        sleep(200).then(function() {
          return admitAndExecute();
        }).then(function() {
          return fetch('/api/propose', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ deployment_id: 'dep-v2', new_version: 'v2' })
          });
        }).then(function() {
          return fetch('/api/replica/prepare', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ replica_id: 'replica-A', deployment_id: 'dep-v2', version: 'v2' })
          });
        }).then(function() {
          return fetch('/api/replica/report', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ replica_id: 'replica-A', deployment_id: 'dep-v2', succeed: true })
          });
        }).then(function() {
          updateStepTabs(2);
          setNarrator('🛡️', '<b>Step 2: Sub-Quorum Safety Block.</b> Rollout to v2 is proposed. Node A is ready, but Node B & C are still loading (1/3 ready). Activation is <b>mathematically blocked</b> to protect users!');
          fetchState();
        });
      } else if (step === 3) {
        jumpToStep(2);
        sleep(600).then(function() {
          return fetch('/api/replica/prepare', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ replica_id: 'replica-B', deployment_id: 'dep-v2', version: 'v2' })
          });
        }).then(function() {
          return fetch('/api/replica/report', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ replica_id: 'replica-B', deployment_id: 'dep-v2', succeed: true })
          });
        }).then(function() {
          updateStepTabs(3);
          setNarrator('✅', '<b>Step 3: Quorum Achieved (2/3 Ready).</b> Node B has passed warmup health checks. Quorum (Q=2) is now satisfied! The <b>Activate v2</b> button is unlocked.');
          fetchState();
        });
      } else if (step === 4) {
        jumpToStep(3);
        sleep(600).then(function() {
          return fetch('/api/activate', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ target_version: 'v2' })
          });
        }).then(function() {
          return admitAndExecute();
        }).then(function() {
          updateStepTabs(4);
          setNarrator('🚀', '<b>Step 4: Activated & Version Fenced!</b> Active version is now v2 (Epoch 2). Request 1 was served on v1; Request 2 was served on v2. <b>Zero downtime & zero mixed versions!</b>');
          fetchState();
        });
      }
    }

    function nextStep() {
      if (currentStep < 4) {
        jumpToStep(currentStep + 1);
      } else {
        jumpToStep(1);
      }
    }

    function prevStep() {
      if (currentStep > 1) {
        jumpToStep(currentStep - 1);
      }
    }

    function autoPlayDemo() {
      var btn = document.getElementById('btn-autoplay');
      btn.innerText = '⏳ Playing Demo...';
      btn.disabled = true;

      jumpToStep(1);
      sleep(1200).then(function() {
        jumpToStep(2);
        return sleep(2000);
      }).then(function() {
        jumpToStep(3);
        return sleep(2000);
      }).then(function() {
        jumpToStep(4);
        return sleep(1500);
      }).then(function() {
        btn.innerText = '▶ Auto-Play Demo';
        btn.disabled = false;
      });
    }

    function admitAndExecute() {
      var reqId = 'REQ-' + String(reqCount++).padStart(3, '0');
      return fetch('/api/request/admit', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ request_id: reqId })
      }).then(function() {
        return fetch('/api/request/execute', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ request_id: reqId })
        });
      }).then(function() {
        fetchState();
      });
    }

    function activateTarget(ver) {
      fetch('/api/activate', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ target_version: ver })
      }).then(function(res) {
        if (!res.ok) {
          res.text().then(function(t) { alert("Safety Gate Notice:\n" + t); });
        }
        fetchState();
      });
    }

    function activateCurrent() {
      if (state && state.deployment) activateTarget(state.deployment.new_version);
    }

    setInterval(fetchState, 1200);
    fetchState();
  </script>
</body>
</html>
`
