(() => {
  const params = new URLSearchParams(window.location.search);
  let apiToken = params.get("token") || "";
  if (apiToken) {
    try { localStorage.removeItem("agy_api_token"); } catch {}
    try { sessionStorage.removeItem("agy_api_token"); } catch {}
    if (window.history?.replaceState) {
      params.delete("token");
      const qs = params.toString();
      const nextState = Object.assign({}, window.history.state || {}, { agyToken: apiToken });
      window.history.replaceState(nextState, "", window.location.pathname + (qs ? "?" + qs : "") + window.location.hash);
    }
  } else {
    apiToken = window.history?.state?.agyToken || "";
  }

  function t(key, vars) {
    return window.AGY_I18N ? window.AGY_I18N.t(key, vars) : key;
  }

  function esc(v) {
    return String(v ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  let sessionExpiredNotified = false;
  async function api(path, opts = {}) {
    const headers = Object.assign({ "Content-Type": "application/json", "X-Agy-Requested-With": "1" }, opts.headers || {});
    if (apiToken) headers["X-Agy-Token"] = apiToken;
    const res = await fetch(path, Object.assign({}, opts, { headers, credentials: "same-origin" }));
    const text = await res.text();
    let data = {};
    try { data = JSON.parse(text); } catch { data = { raw: text }; }
    if (res.status === 401) {
      if (typeof stopHealthMonitoring === "function") stopHealthMonitoring();
      if (!sessionExpiredNotified) {
        sessionExpiredNotified = true;
        toast(t("auth.sessionExpired") || "Session expired — press O in terminal to reopen AgyConnect.", true);
      }
    }
    if (!res.ok) throw new Error(data.error || text || `HTTP ${res.status}`);
    return data;
  }

  async function copyText(text) {
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      document.execCommand("copy");
      ta.remove();
    }
  }

  let toastTimer = null;
  function toast(msg, isErr = false) {
    const el = document.getElementById("toast");
    el.textContent = msg;
    el.style.borderColor = isErr ? "var(--danger)" : "var(--primary)";
    el.classList.remove("hidden");
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => el.classList.add("hidden"), 4500);
  }

  // Theme switcher (dark default, light optional)
  function applyTheme(theme) {
    const isLight = theme === "light";
    document.documentElement.classList.toggle("light", isLight);
    document.documentElement.classList.toggle("dark", !isLight);
    const sunIcon = document.getElementById("theme-icon-sun");
    const moonIcon = document.getElementById("theme-icon-moon");
    if (sunIcon) sunIcon.classList.toggle("hidden", !isLight);
    if (moonIcon) moonIcon.classList.toggle("hidden", isLight);
    try { localStorage.setItem("agy_theme", isLight ? "light" : "dark"); } catch {}
  }
  (function initTheme() {
    let saved = "dark";
    try { saved = localStorage.getItem("agy_theme") || "dark"; } catch {}
    applyTheme(saved);
    const toggleBtn = document.getElementById("btn-theme-toggle");
    if (toggleBtn) {
      toggleBtn.addEventListener("click", () => {
        const next = document.documentElement.classList.contains("light") ? "dark" : "light";
        applyTheme(next);
      });
    }
  })();

  function readSessionJSON(key) {
    try {
      const raw = sessionStorage.getItem(key);
      return raw ? JSON.parse(raw) : null;
    } catch {
      return null;
    }
  }

  function writeSessionJSON(key, val) {
    try {
      sessionStorage.setItem(key, JSON.stringify(val));
    } catch {}
  }

  let quotaRefreshInFlight = false;
  let quotaRefreshPromise = null;
  let lastAutoQuotaAt = (() => {
    try { return Number(sessionStorage.getItem("agy_last_quota_at") || "0") || 0; } catch { return 0; }
  })();

  let accountsRenderVersion = 0;
  let accountOpInFlight = false;
  let switchingAccountName = null;

  function setAccountButtonsDisabled(disabled) {
    const saveBtn = document.getElementById("btn-account-save");
    if (saveBtn) saveBtn.disabled = disabled;
    document.querySelectorAll("[data-acct-switch], [data-acct-del], [data-dash-acct-switch]").forEach((el) => {
      el.disabled = disabled;
    });
  }

  function renderSwitchButtonMarkup(isActive, isSwitching) {
    if (isSwitching) {
      return `<span class="acct-btn-spinner" aria-hidden="true"></span><span>${esc(t("acct.switching"))}</span>`;
    }
    return esc(isActive ? t("btn.active") : t("btn.switch"));
  }

  function syncAccountSwitchButtons() {
    document.querySelectorAll("[data-acct-switch], [data-dash-acct-switch]").forEach((btn) => {
      const name = btn.dataset.acctSwitch ?? btn.dataset.dashAcctSwitch;
      const isActive = btn.classList.contains("is-active");
      const isSwitching = switchingAccountName !== null && name === switchingAccountName;
      btn.classList.toggle("is-switching", isSwitching);
      btn.setAttribute("aria-busy", isSwitching ? "true" : "false");
      btn.innerHTML = renderSwitchButtonMarkup(isActive, isSwitching);
    });
  }

  async function switchAccountProfile(name) {
    if (!name || accountOpInFlight) return;
    accountOpInFlight = true;
    switchingAccountName = name;
    accountsRenderVersion++;
    setAccountButtonsDisabled(true);
    syncAccountSwitchButtons();
    try {
      const res = await api("/api/accounts/switch", {
        method: "POST",
        body: JSON.stringify({ name, restart: true }),
      });
      if (res?.warning) {
        toast(res.warning, true);
      } else {
        toast(t("acct.switched", { name }));
      }
      switchingAccountName = null;
      await refreshAll();
    } catch (e) {
      toast(e.message, true);
    } finally {
      switchingAccountName = null;
      accountOpInFlight = false;
      setAccountButtonsDisabled(false);
      syncAccountSwitchButtons();
    }
  }

  function formatSavedAt(iso) {
    if (!iso) return "-";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    try {
      return d.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
    } catch {
      return iso;
    }
  }

  function mergeAccountsResponse(prev, res) {
    const merged = {
      ...(prev || {}),
      ...(res || {}),
      active: res?.active || prev?.active,
      accounts: res?.accounts || prev?.accounts || [],
    };
    if (
      merged.active?.signed_in &&
      !merged.active.profile_name &&
      !merged.active.quota &&
      prev?.active?.quota &&
      ((merged.active.fingerprint && merged.active.fingerprint === prev.active.fingerprint) ||
        (!merged.active.fingerprint && merged.active.email && merged.active.email === prev.active.email))
    ) {
      merged.active = { ...merged.active, quota: prev.active.quota };
    }
    return merged;
  }

  function applyAccountsSnapshot(res) {
    if (!res || (!res.active && !res.accounts)) return null;
    const merged = mergeAccountsResponse(window.__lastAccounts, res);
    window.__lastAccounts = merged;
    writeSessionJSON("agy_cache_accounts", merged);
    renderAccounts(merged);
    return merged;
  }

  async function autoRefreshQuota(force = false) {
    if (accountOpInFlight) return null;
    if (quotaRefreshInFlight) {
      if (!force || !quotaRefreshPromise) return null;
      await quotaRefreshPromise.catch(() => {});
      if (accountOpInFlight || quotaRefreshInFlight) return null;
    }
    const now = Date.now();
    if (!force && now - lastAutoQuotaAt < 45000) return null;
    const reqVer = accountsRenderVersion;
    quotaRefreshInFlight = true;
    lastAutoQuotaAt = now;
    try { sessionStorage.setItem("agy_last_quota_at", String(now)); } catch {}
    const run = (async () => {
      try {
        const res = await api("/api/accounts/quota", {
          method: "POST",
          body: JSON.stringify({ if_stale: !force }),
        });
        if (reqVer !== accountsRenderVersion || accountOpInFlight) return null;
        applyAccountsSnapshot(res);
        return res;
      } catch {
        // Silent background refresh; user can still click Refresh Credits explicitly.
        return null;
      } finally {
        quotaRefreshInFlight = false;
        quotaRefreshPromise = null;
      }
    })();
    quotaRefreshPromise = run;
    return run;
  }

  // Tabs
  function activateTab(tabName) {
    const targetBtn = document.querySelector(`.tab[data-tab="${tabName}"]`);
    const targetPanel = document.getElementById("tab-" + tabName);
    if (!targetBtn || !targetPanel) return false;
    document.querySelectorAll(".tab").forEach((b) => {
      b.classList.remove("active");
      b.setAttribute("aria-selected", "false");
    });
    document.querySelectorAll(".tab-panel").forEach((p) => p.classList.remove("active"));
    targetBtn.classList.add("active");
    targetBtn.setAttribute("aria-selected", "true");
    targetPanel.classList.add("active");
    try { sessionStorage.setItem("agy_active_tab", tabName); } catch {}
    return true;
  }

  document.querySelectorAll(".tab").forEach((btn) => {
    btn.addEventListener("click", () => {
      const tabName = btn.dataset.tab;
      activateTab(tabName);
      if (tabName === "dashboard" || tabName === "accounts") {
        autoRefreshQuota(false);
      } else if (tabName === "diagnostics") {
        refreshLogs();
        refreshTraffic();
      }
    });
  });

  setInterval(() => {
    if (document.hidden) return;
    const activeTab = document.querySelector(".tab.active");
    const tabName = activeTab && activeTab.dataset ? activeTab.dataset.tab : "";
    if (tabName === "dashboard" || tabName === "accounts") {
      autoRefreshQuota(false);
    }
  }, 60000);

  setInterval(() => {
    if (document.hidden) return;
    const activeTab = document.querySelector(".tab.active");
    const tabName = activeTab && activeTab.dataset ? activeTab.dataset.tab : "";
    if (tabName === "diagnostics") {
      refreshTraffic();
    }
  }, 4000);

  async function refreshAll(opts = {}) {
    const forceQuota = Boolean(opts && opts.forceQuota === true);
    const skipQuota = Boolean(opts && opts.skipQuota === true);
    const skipAccounts = Boolean(opts && opts.skipAccounts === true);
    const refreshBtn = document.getElementById("btn-refresh");
    if (refreshBtn) {
      refreshBtn.classList.add("is-spinning");
      refreshBtn.disabled = true;
    }
    try {
      const reqs = [
        api("/api/status"),
        api("/api/vpn/pool"),
        skipAccounts ? Promise.resolve(null) : api("/api/accounts"),
        api("/api/vpn/scan/status").catch(() => null),
      ];
      const [st, pool, accts, scanSt] = await Promise.all(reqs);
      const stopBtn = document.getElementById("btn-scan-stop");
      if (stopBtn && scanSt) {
        stopBtn.classList.toggle("hidden", scanSt.status !== "running");
      }
      window.__lastStatus = st;
      window.__lastPool = pool;
      writeSessionJSON("agy_cache_status", st);
      writeSessionJSON("agy_cache_pool", pool);
      renderStatus(st);
      renderPool(pool);
      if (accts) {
        applyAccountsSnapshot(accts);
        if (accts.pending_add) {
          document.getElementById("add-account-modal")?.classList.remove("hidden");
        }
      }
      if (!skipQuota) {
        const activeTab = document.querySelector(".tab.active")?.dataset?.tab || "";
        if (forceQuota && (activeTab === "accounts" || activeTab === "dashboard")) {
          await autoRefreshQuota(true);
        } else {
          autoRefreshQuota(false);
        }
      }
    } catch (e) {
      toast(t("toast.refreshFailed", { err: e.message }), true);
    } finally {
      if (refreshBtn) {
        refreshBtn.classList.remove("is-spinning");
        refreshBtn.disabled = false;
      }
    }
  }

  function isDirectIPClean() {
    const ipRes = window.__lastIPReport;
    if (!ipRes || ipRes.geo?.is_restricted) return false;
    if (ipRes.status === "ok") return true;
    if (ipRes.status === "reachable") {
      const pd = ipRes.probe_details || {};
      return !!(pd["cloudcode-pa"]?.ok && pd["daily-cloudcode-pa"]?.ok);
    }
    return false;
  }

  function computeAntigravityReadiness(st) {
    const status = st || window.__lastStatus || {};
    const rt = status.vpn_runtime || {};
    const vpnState = status.vpn_state || {};
    const ipRes = window.__lastIPReport;
    const vpnRunning = !!rt.running;
    const vpnEnabled = !!vpnState.enabled;
    const diags = status.diagnostics || [];
    const unlockerDiag = diags.find((d) => d.name === "unlockers" && !d.ok);

    if (status.proxy_healthy === false) {
      return { ready: false, state: "blocked", reason: t("dash.ready.proxyStopped") };
    }
    if (status.ca_ready === false) {
      return { ready: false, state: "blocked", reason: t("dash.ready.caMissing") };
    }
    if (unlockerDiag) {
      return { ready: false, state: "blocked", reason: t("dash.ready.unlockerConflict") };
    }
    if (rt.last_error && !vpnRunning) {
      return { ready: false, state: "blocked", reason: t("dash.ready.vpnFailed", { err: rt.last_error }) };
    }
    if (vpnEnabled && !vpnRunning) {
      return { ready: false, state: "connecting", reason: t("dash.vpn.connectingNode") };
    }
    if (ipRes && (ipRes.status === "blocked" || ipRes.geo?.is_restricted)) {
      return { ready: false, state: "blocked", reason: t("dash.ready.ipBlocked") };
    }
    if (ipRes && (ipRes.status === "error" || ipRes.error)) {
      return { ready: false, state: "blocked", reason: t("dash.ready.unreachable") };
    }
    if (ipRes && !isDirectIPClean() && !vpnRunning) {
      return { ready: false, state: "blocked", reason: t("dash.ready.notClean") };
    }
    return { ready: true, state: "ready", reason: "" };
  }

  const HERO_ICON_READY = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="12 2 2 7 12 12 22 7 12 2" /><polyline points="2 17 12 22 22 17" /><polyline points="2 12 12 17 22 12" /></svg>`;
  const HERO_ICON_BLOCKED = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10" /><line x1="15" y1="9" x2="9" y2="15" /><line x1="9" y1="9" x2="15" y2="15" /></svg>`;

  function renderStatus(st) {
    window.__lastStatus = st;
    evaluateStatusAlerts(st);
    if (st?.star_prompt && typeof st.star_prompt.show === "boolean") {
      starPromptEligible = st.star_prompt.show;
    }
    if (st?.proxy_healthy && st?.app_attached && (st?.vpn_state?.running || window.__lastIPReport?.status === "ok")) {
      setTimeout(maybeTriggerStarPrompt, 800);
    }
    window.__xrayPath = st.xray_path || "";
    window.__xrayInstalled = !!st.xray_installed;
    if (st.xray_install) {
      renderXrayInstall(st.xray_install);
    }
    const xrayGate = document.getElementById("vpn-xray-gate");
    const vpnWorkspace = document.getElementById("vpn-workspace");
    if (xrayGate) xrayGate.classList.toggle("hidden", !!st.xray_installed);
    if (vpnWorkspace) vpnWorkspace.classList.toggle("hidden", !st.xray_installed);
    const gateLink = document.getElementById("gate-xray-asset-link");
    if (gateLink && st.xray_download_url) {
      gateLink.href = st.xray_download_url;
      gateLink.textContent = st.xray_asset || "Xray-core";
    }
    const gateBinDir = document.getElementById("gate-xray-bin-dir");
    if (gateBinDir && st.xray_bin_dir) gateBinDir.textContent = st.xray_bin_dir;
    const gateExeRow = document.getElementById("gate-xray-exe-row");
    const gateExeDir = document.getElementById("gate-xray-exe-dir");
    if (gateExeDir && st.xray_exe_bin_dir) {
      gateExeDir.textContent = st.xray_exe_bin_dir;
      if (gateExeRow) gateExeRow.classList.remove("hidden");
    } else if (gateExeRow) {
      gateExeRow.classList.add("hidden");
    }
    document.getElementById("version-badge").textContent = st.version || "v2";
    const sbVer = document.getElementById("sidebar-version-badge");
    if (sbVer) sbVer.textContent = st.version || "v2";

    const proxyBadge = document.getElementById("dash-proxy-badge");
    const proxyStatusText = document.getElementById("dash-proxy-status-text");
    const proxyPortEl = document.getElementById("dash-proxy-port");
    const caCertEl = document.getElementById("dash-ca-cert");
    const agyPidsEl = document.getElementById("dash-agy-pids");

    const readiness = computeAntigravityReadiness(st);
    window.__agyReadiness = readiness;
    const isBlocked = readiness.state === "blocked";
    const isConnecting = readiness.state === "connecting";

    if (proxyBadge) {
      proxyBadge.className = "dash-pill " + (isBlocked ? "is-error" : (isConnecting ? "is-secondary" : "is-primary"));
    }
    if (proxyStatusText) {
      proxyStatusText.textContent = isBlocked
        ? (st.proxy_healthy ? t("dash.ready.badgeBlocked") : t("dash.proxy.stopped"))
        : (isConnecting ? t("dash.ready.badgeConnecting") : t("dash.proxy.running"));
    }
    const inlineStatus = document.getElementById("dash-hero-inline-status");
    const inlineStatusText = document.getElementById("dash-hero-inline-text");
    if (inlineStatus) {
      inlineStatus.className = "dash-inline-status " + (isBlocked ? "is-error" : (isConnecting ? "is-secondary" : "is-primary"));
    }
    if (inlineStatusText) {
      inlineStatusText.textContent = isBlocked
        ? (st.proxy_healthy ? t("dash.ready.badgeBlocked") : t("dash.proxy.stopped"))
        : (isConnecting ? t("dash.ready.badgeConnecting") : t("dash.proxy.active"));
    }
    const sbLine = document.getElementById("sidebar-status-line");
    const sbText = document.getElementById("sidebar-status-text");
    if (sbLine) sbLine.classList.toggle("is-error", isBlocked);
    if (sbText) {
      sbText.textContent = isBlocked
        ? (st.proxy_healthy ? t("dash.ready.badgeBlocked") : t("dash.proxy.stopped"))
        : (isConnecting ? t("dash.ready.badgeConnecting") : t("dash.proxy.running"));
    }
    const headerStatusPill = document.getElementById("header-status-pill");
    const headerStatusText = document.getElementById("header-status-text");
    if (headerStatusPill) {
      headerStatusPill.classList.toggle("is-error", isBlocked);
    }
    if (headerStatusText) {
      headerStatusText.textContent = isBlocked
        ? (st.proxy_healthy ? t("dash.ready.badgeBlocked") : t("dash.proxy.stopped"))
        : (isConnecting ? t("dash.ready.badgeConnecting") : t("dash.proxy.running"));
    }
    const heroOrb = document.getElementById("dash-hero-orb");
    if (heroOrb) {
      heroOrb.classList.toggle("is-error", isBlocked);
      heroOrb.classList.toggle("is-ready", !isBlocked);
      heroOrb.innerHTML = isBlocked ? HERO_ICON_BLOCKED : HERO_ICON_READY;
    }
    if (proxyPortEl) {
      proxyPortEl.textContent = st.proxy_port ? String(st.proxy_port) : "-";
    }
    if (caCertEl) {
      caCertEl.textContent = st.ca_ready ? t("dash.proxy.ready") : t("dash.proxy.missing");
      caCertEl.className = "dash-metric-md " + (st.ca_ready ? "dash-text-primary" : "dash-text-error");
    }
    const pidCount = (st.app_pids || []).length;
    const unattachedCount = (st.unattached_pids || []).length;
    if (agyPidsEl) {
      const pidLabel = t(pidCount === 1 ? "dash.proxy.pidSingular" : "dash.proxy.pidPlural", { count: pidCount });
      if (pidCount > 0 && unattachedCount > 0) {
        agyPidsEl.textContent = `${pidLabel} · ${t("dash.proxy.notAttached")}`;
        agyPidsEl.className = "dash-metric-md dash-text-secondary";
      } else if (pidCount > 0) {
        agyPidsEl.textContent = `${pidLabel} · ${t("dash.proxy.attached")}`;
        agyPidsEl.className = "dash-metric-md dash-text-primary";
      } else {
        agyPidsEl.textContent = pidLabel;
        agyPidsEl.className = "dash-metric-md";
      }
    }
    const launchBtnEl = document.getElementById("btn-app-launch");
    const launchLabelEl = document.getElementById("dash-agy-launch-label");
    if (launchBtnEl) {
      launchBtnEl.classList.toggle("dash-btn-primary", !isBlocked);
      launchBtnEl.classList.toggle("dash-btn-danger-outline", isBlocked);
    }
    if (launchLabelEl) {
      const wantKey = isBlocked
        ? "dash.ready.launchBlocked"
        : ((pidCount > 0 && unattachedCount > 0) ? "dash.proxy.refreshAttach" : "dash.proxy.launch");
      launchLabelEl.dataset.i18n = wantKey;
      launchLabelEl.textContent = t(wantKey);
    }

    const cliCmdEl = document.getElementById("dash-cli-exec-cmd");
    if (cliCmdEl) {
      cliCmdEl.textContent = st.cli_exec_cmd || "agyconnect exec -- agy";
    }
    const cliPillEl = document.getElementById("dash-cli-shim-pill");
    if (cliPillEl) {
      const shim = st.cli_shim || {};
      let key = "dash.proxy.cliManual";
      let cls = "dash-cli-pill";
      if (shim.installed && shim.in_path) {
        key = "dash.proxy.cliReady";
        cls = "dash-cli-pill is-ready";
      } else if (shim.installed) {
        key = "dash.proxy.cliRestart";
        cls = "dash-cli-pill is-warn";
      }
      cliPillEl.className = cls;
      cliPillEl.dataset.i18n = key;
      cliPillEl.textContent = t(key);
    }

    const rt = st.vpn_runtime || {};
    const vpnState = st.vpn_state || {};
    const vpnBadge = document.getElementById("dash-vpn-badge");
    const vpnStatusText = document.getElementById("dash-vpn-status-text");
    const vpnBtn = document.getElementById("btn-dash-vpn-connect");
    const wizardBtn = document.getElementById("btn-start-wizard");
    const activeNodeEl = document.getElementById("dash-vpn-active-node");
    const exitOrgEl = document.getElementById("dash-exit-org");

    const vpnRunning = !!rt.running;
    const vpnEnabled = !!vpnState.enabled;
    const ipClean = isDirectIPClean();
    const hasServers = Array.isArray(vpnState.servers) ? vpnState.servers.length > 0 : ((window.__lastPool?.servers || []).length > 0);
    window.__dashVpnRunning = vpnRunning || vpnEnabled;

    if (vpnBadge && vpnStatusText) {
      if (vpnRunning) {
        vpnBadge.className = "dash-pill is-primary";
        vpnStatusText.textContent = t("dash.vpn.connected");
      } else if (vpnEnabled) {
        vpnBadge.className = "dash-pill is-secondary";
        vpnStatusText.textContent = rt.status || t("dash.vpn.connecting");
      } else if (rt.last_error) {
        vpnBadge.className = "dash-pill is-error";
        vpnStatusText.textContent = t("dash.vpn.error");
      } else if (ipClean) {
        vpnBadge.className = "dash-pill is-primary";
        vpnStatusText.textContent = t("dash.vpn.directClean");
      } else {
        vpnBadge.className = "dash-pill is-muted";
        vpnStatusText.textContent = t("dash.vpn.disconnected");
      }
    }
    if (vpnBtn) {
      if (vpnRunning || vpnEnabled) {
        vpnBtn.textContent = t("dash.vpn.disconnectVpn");
        vpnBtn.classList.remove("hidden");
      } else if (hasServers && !ipClean) {
        vpnBtn.textContent = t("dash.vpn.connectTop");
        vpnBtn.classList.remove("hidden");
      } else {
        vpnBtn.classList.add("hidden");
      }
    }
    if (wizardBtn) {
      wizardBtn.classList.toggle("hidden", vpnRunning || vpnEnabled || ipClean);
      wizardBtn.textContent = hasServers ? t("dash.vpn.wizard") : t("dash.vpn.wizardSetup");
    }
    if (activeNodeEl) {
      if (vpnRunning && rt.server_name) {
        const poolServers = window.__lastPool?.servers || vpnState.servers || [];
        const activeSrv = (rt.active_index >= 0 && rt.active_index < poolServers.length) ? poolServers[rt.active_index] : null;
        const meta = activeSrv ? [activeSrv.protocol, activeSrv.country_code, activeSrv.latency_ms ? `${activeSrv.latency_ms} ms` : ""].filter(Boolean).join(" · ") : "";
        activeNodeEl.textContent = meta
          ? t("dash.vpn.connectedNodeMeta", { name: rt.server_name, meta })
          : t("dash.vpn.connectedNode", { name: rt.server_name });
        activeNodeEl.className = "dash-vpn-active-node";
      } else if (vpnEnabled && !vpnRunning) {
        activeNodeEl.textContent = t("dash.vpn.connectingNode");
        activeNodeEl.className = "dash-vpn-active-node is-warn";
      } else {
        activeNodeEl.textContent = "";
        activeNodeEl.className = "dash-vpn-active-node hidden";
      }
    }
    if (exitOrgEl && !window.__lastExitOrg) {
      exitOrgEl.textContent = vpnRunning && rt.server_name
        ? t("dash.vpn.exitVerify")
        : (rt.last_error ? `${t("dash.vpn.error")}: ${rt.last_error}` : (ipClean ? t("dash.vpn.cleanHint") : t("dash.vpn.disconnectedHint")));
    }
    updateAlertBanner();

    const coreVer = document.getElementById("diag-core-version");
    const coreCA = document.getElementById("diag-core-ca");
    const coreChan = document.getElementById("diag-core-channel");
    const verStr = st.version || "v2";
    if (coreVer) coreVer.textContent = verStr;
    if (coreCA) {
      coreCA.textContent = st.ca_ready ? t("diag.trusted") : t("dash.proxy.missing");
      coreCA.className = "diag-metric-val " + (st.ca_ready ? "is-primary" : "is-bad");
    }
    if (coreChan) {
      coreChan.textContent = verStr.toLowerCase().includes("dev") ? t("diag.channelDev") : t("diag.channelStable");
    }

    const diagLabels = {
      proxy: t("diag.items.proxy"),
      ca: t("diag.items.ca"),
      antigravity_app: t("diag.items.antigravity_app"),
      unlockers: t("diag.items.unlockers"),
      xray: t("diag.items.xray"),
    };
    const diags = st.diagnostics || [];
    const diagBody = document.getElementById("diag-body");
    if (diagBody) {
      diagBody.innerHTML = diags.map((d) => {
        const label = diagLabels[d.name] || d.name;
        const summaryText = d.summary || (d.ok ? t("diag.items.ok") : (d.code || t("diag.items.fail")));
        const fixBtn = (d.name === "unlockers" && !d.ok)
          ? `<button type="button" class="dash-btn-sm dash-btn-primary js-fix-unlockers">${esc(t("dash.alert.cleanUnlockers"))}</button>`
          : "";
        return `<div class="diag-list-row">
          <div class="diag-list-left">
            <span class="diag-dot ${d.ok ? "is-ok" : "is-bad"}"></span>
            <span class="diag-list-name">${esc(label)}</span>
          </div>
          <div class="diag-list-right">
            <span class="diag-list-summary">${esc(summaryText)}</span>
            ${fixBtn}
          </div>
        </div>`;
      }).join("");
      diagBody.querySelectorAll(".js-fix-unlockers").forEach((btn) => {
        btn.addEventListener("click", async () => {
          btn.disabled = true;
          try {
            await api("/api/diagnostics/resolve-unlockers", { method: "POST" });
            toast(t("diag.unlockersCleaned"));
            await refreshAll();
          } catch (e) {
            toast(e.message, true);
          } finally {
            btn.disabled = false;
          }
        });
      });
    }

    const allDiagOk = diags.length > 0 && diags.every((d) => d.ok);
    const diagDot = document.getElementById("diag-footer-dot");
    const diagFooter = document.getElementById("diag-footer-status");
    if (diagDot) {
      diagDot.classList.toggle("is-ok", allDiagOk);
      diagDot.classList.toggle("is-bad", diags.length > 0 && !allDiagOk);
    }
    if (diagFooter && !window.__diagProbeFooterSet) {
      diagFooter.textContent = allDiagOk
        ? t("diag.footerAllOk")
        : t("diag.footerAttention");
    }

    const heroSub = document.getElementById("dash-hero-subtitle");
    if (heroSub) {
      if (isBlocked) {
        heroSub.textContent = t("dash.ready.cannotEnter", { reason: readiness.reason });
        heroSub.classList.remove("hidden");
        heroSub.classList.add("is-error");
      } else if (isConnecting) {
        heroSub.textContent = readiness.reason;
        heroSub.classList.remove("hidden");
        heroSub.classList.remove("is-error");
      } else {
        heroSub.classList.add("hidden");
        heroSub.classList.remove("is-error");
      }
    }
    const xrayBtn = document.getElementById("btn-install-xray");
    if (xrayBtn) xrayBtn.classList.remove("hidden");
    if (st?.xray_install?.active) {
      startXrayProgressPolling();
    }
    const enBtn = document.getElementById("btn-proxy-enable");
    const disBtn = document.getElementById("btn-proxy-disable");
    if (enBtn) enBtn.classList.toggle("hidden", !!st.proxy_healthy);
    if (disBtn) disBtn.classList.toggle("hidden", !st.proxy_healthy);

    const sp = st.system_proxy || {};
    const spBtn = document.getElementById("btn-sysproxy-toggle");
    const spText = document.getElementById("btn-sysproxy-text");
    window.__sysProxyActive = !!sp.active;
    if (spBtn) {
      spBtn.classList.toggle("hidden", sp.supported === false);
      spBtn.classList.toggle("dash-btn-active", !!sp.active);
    }
    if (spText) {
      spText.textContent = sp.active ? t("dash.proxy.toggleOn") : t("dash.proxy.toggleOff");
    }
  }

  let activeProtoFilter = "all";
  let dashProtoFilter = "all";
  let poolSearchQuery = "";

  function normalizeProto(proto) {
    const p = String(proto || "").trim().toLowerCase();
    if (p === "ss") return "shadowsocks";
    return p;
  }

  function formatSpeed(kbps) {
    if (!kbps) return "-";
    const kBps = kbps / 8;
    if (kBps >= 1000) return (kBps / 1000).toFixed(1) + " MB/s";
    return Math.round(kBps) + " KB/s";
  }

  function applyPoolFilters() {
    const rows = document.querySelectorAll("#vpn-pool-body tr[data-proto]");
    rows.forEach((row) => {
      const matchesProto = activeProtoFilter === "all" || row.dataset.proto === activeProtoFilter;
      const matchesSearch = !poolSearchQuery || row.textContent.toLowerCase().includes(poolSearchQuery);
      row.classList.toggle("hidden", !(matchesProto && matchesSearch));
    });
  }

  function applyDashPoolFilters() {
    const rows = document.querySelectorAll("#dash-vpn-pool-tbody tr[data-proto]");
    rows.forEach((row) => {
      const matchesProto = dashProtoFilter === "all" || row.dataset.proto === dashProtoFilter;
      row.classList.toggle("hidden", !matchesProto);
    });
  }

  function renderNodeFlag(srv) {
    const cc = String(srv.country_code || "").toUpperCase() || (String(srv.name || "").match(/^([A-Z]{2})\b/) || [])[1] || "";
    if (cc === "US") {
      return `<svg class="dash-flag-svg" viewBox="0 0 20 14" aria-hidden="true"><rect width="20" height="14" fill="#B22234"/><path d="M0 2H20M0 5H20M0 8H20M0 11H20" stroke="#FFFFFF" stroke-width="1.2"/><rect width="9" height="7" fill="#3C3B6E"/></svg>`;
    }
    if (cc === "CA") {
      return `<svg class="dash-flag-svg" viewBox="0 0 20 14" aria-hidden="true"><rect width="20" height="14" fill="#FFFFFF"/><rect width="5" height="14" fill="#D80621"/><rect x="15" width="5" height="14" fill="#D80621"/><path d="M10 3L11.2 6H13L11.5 7.5L12 10L10 8.5L8 10L8.5 7.5L7 6H8.8L10 3Z" fill="#D80621"/></svg>`;
    }
    if (cc === "DE") {
      return `<svg class="dash-flag-svg" viewBox="0 0 20 14" aria-hidden="true"><rect width="20" height="4.7" fill="#111827"/><rect y="4.7" width="20" height="4.7" fill="#DC2626"/><rect y="9.4" width="20" height="4.6" fill="#FBBF24"/></svg>`;
    }
    if (cc === "NL") {
      return `<svg class="dash-flag-svg" viewBox="0 0 20 14" aria-hidden="true"><rect width="20" height="4.7" fill="#AE1C28"/><rect y="4.7" width="20" height="4.7" fill="#FFFFFF"/><rect y="9.4" width="20" height="4.6" fill="#21468B"/></svg>`;
    }
    if (cc === "GB" || cc === "UK") {
      return `<svg class="dash-flag-svg" viewBox="0 0 20 14" aria-hidden="true"><rect width="20" height="14" fill="#012169"/><path d="M0 0L20 14M20 0L0 14" stroke="#FFF" stroke-width="2.2"/><path d="M0 0L20 14M20 0L0 14" stroke="#C8102E" stroke-width="1"/><path d="M10 0V14M0 7H20" stroke="#FFF" stroke-width="3.6"/><path d="M10 0V14M0 7H20" stroke="#C8102E" stroke-width="2"/></svg>`;
    }
    return `<svg class="dash-flag-svg" viewBox="0 0 20 14" aria-hidden="true"><rect width="20" height="14" rx="2" fill="#1C263B"/><circle cx="10" cy="7" r="3.5" fill="none" stroke="#4EDEA3" stroke-width="1.2"/></svg>`;
  }

  function renderPool(pool) {
    const isOn = !!(pool.running || pool.enabled);
    const stBadge = document.getElementById("vpn-pool-status");
    if (stBadge) {
      stBadge.textContent = pool.running ? t("dash.vpn.connected") : (pool.enabled ? (pool.status || t("dash.vpn.connecting")) : t("dash.vpn.disconnected"));
      stBadge.className = "vpn-status-pill " + (pool.running ? "ok" : (pool.enabled ? "is-running" : "bad"));
    }
    const conBtn = document.getElementById("btn-vpn-connect");
    const disBtn = document.getElementById("btn-vpn-disconnect");
    if (conBtn) conBtn.classList.toggle("hidden", isOn);
    if (disBtn) disBtn.classList.toggle("hidden", !isOn);

    const tbody = document.getElementById("vpn-pool-body");
    const servers = pool.servers || [];
    const activeIdx = pool.active_index ?? -1;
    const running = !!pool.running;

    const allFilterBtn = document.querySelector('.vpn-filter-btn[data-proto-filter="all"]');
    if (allFilterBtn) allFilterBtn.textContent = t("vpn.pool.filterAll", { count: servers.length });

    if (!servers.length) {
      tbody.innerHTML = `<tr class="vpn-empty-row"><td colspan="8">${esc(t("vpn.pool.empty"))}</td></tr>`;
    } else {
      tbody.innerHTML = servers.map((s, i) => {
        const isActive = i === activeIdx && running;
        const state = isActive ? t("btn.active") : (s.status || "ok");
        const protoRaw = s.protocol || "-";
        const protoNorm = normalizeProto(protoRaw);
        const cc = s.country_code || "-";
        const pingMs = Number(s.latency_ms || 0);
        const pingText = pingMs ? `${pingMs} ms` : "-";
        const pingClass = !pingMs ? "vpn-cell-outline" : (pingMs < 1000 ? "vpn-cell-primary" : "vpn-cell-secondary");
        const speedText = formatSpeed(s.speed_kbps);
        const speedClass = isActive && s.speed_kbps ? "vpn-cell-primary" : "vpn-cell-on";
        return `<tr data-proto="${esc(protoNorm)}" class="${isActive ? "is-active-row" : ""}">
          <td class="vpn-num vpn-cell-outline">${i + 1}</td>
          <td class="vpn-cell-name">
            <div class="dash-node-cell">
              ${renderNodeFlag(s)}
              <span class="dash-node-name-text">${esc(s.name || s.link)}</span>
            </div>
          </td>
          <td><span class="dash-proto-pill">${esc(protoRaw)}</span></td>
          <td class="${cc === "-" ? "vpn-cell-outline" : "vpn-cell-on"}">${esc(cc)}</td>
          <td class="vpn-num ${pingClass}">${esc(pingText)}</td>
          <td class="vpn-num ${speedClass}">${esc(speedText)}</td>
          <td><span class="vpn-state-pill">${esc(state)}</span></td>
          <td class="vpn-td-right">
            <div class="vpn-row-actions">
              <button type="button" class="vpn-btn-use ${isActive ? "is-active" : ""}" data-switch-idx="${i}">${esc(isActive ? t("btn.active") : t("btn.use"))}</button>
              <button type="button" class="vpn-btn-copy-icon" data-copy-link="${esc(s.link)}" title="${esc(t("vpn.pool.copyLinkTitle"))}" aria-label="${esc(t("vpn.pool.copyLinkTitle"))}">
                <svg class="vpn-btn-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <rect x="9" y="9" width="13" height="13" rx="2" ry="2" />
                  <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
                </svg>
              </button>
            </div>
          </td>
        </tr>`;
      }).join("");
    }

    const footerDot = document.getElementById("vpn-footer-dot");
    const footerStatus = document.getElementById("vpn-footer-status");
    const activeNode = (activeIdx >= 0 && activeIdx < servers.length) ? servers[activeIdx] : null;
    if (footerDot) footerDot.classList.toggle("is-active", !!(activeNode && running));
    if (footerStatus) {
      if (activeNode && running) {
        const name = activeNode.name || activeNode.link || t("th.node");
        const proto = activeNode.protocol || "-";
        const cc = activeNode.country_code || "-";
        const ping = activeNode.latency_ms ? `${activeNode.latency_ms} ms` : "-";
        footerStatus.textContent = t("vpn.pool.activeNode", { name, proto, cc, ping });
      } else {
        footerStatus.textContent = t("vpn.pool.noActiveNode");
      }
    }

    applyPoolFilters();

    tbody.querySelectorAll("[data-copy-link]").forEach((b) => {
      b.addEventListener("click", async () => {
        await copyText(b.dataset.copyLink);
        toast(t("vpn.pool.copiedLink"));
      });
    });
    tbody.querySelectorAll("[data-switch-idx]").forEach((b) => {
      b.addEventListener("click", async () => {
        try {
          await api("/api/vpn/switch", { method: "POST", body: JSON.stringify({ index: Number(b.dataset.switchIdx) }) });
          toast(t("vpn.pool.switched"));
          refreshAll();
        } catch (e) { toast(e.message, true); }
      });
    });

    // Dashboard Minimal VPN Pool
    const dashCountEl = document.getElementById("dash-pool-count");
    if (dashCountEl && !dashCountEl.classList.contains("is-running")) {
      const countLabel = t(servers.length === 1 ? "dash.pool.nodesReadySingular" : "dash.pool.nodesReadyPlural", { count: servers.length });
      dashCountEl.textContent = `• ${countLabel}`;
    }
    const dashTbody = document.getElementById("dash-vpn-pool-tbody");
    if (dashTbody) {
      if (!servers.length) {
        dashTbody.innerHTML = `<tr class="dash-empty-row"><td colspan="4">${esc(t("dash.pool.empty"))}</td></tr>`;
      } else {
        dashTbody.innerHTML = servers.map((s, i) => {
          const isActive = i === activeIdx && running;
          const protoRaw = s.protocol || "-";
          const protoNorm = normalizeProto(protoRaw);
          const pingMs = Number(s.latency_ms || 0);
          const pingText = pingMs ? `${pingMs} ms` : "-";
          const pingColor = !pingMs ? "#94A3B8" : (pingMs < 1000 ? "#4EDEA3" : "#F59E0B");
          return `<tr data-proto="${esc(protoNorm)}" class="${isActive ? "is-active-row" : ""}">
            <td class="dash-node-name" title="${esc(s.name || s.link)}">
              <div class="dash-node-cell">
                ${renderNodeFlag(s)}
                <span class="dash-node-name-text">${esc(s.name || s.link)}</span>
              </div>
            </td>
            <td class="dash-node-proto"><span class="dash-proto-pill">${esc(protoRaw)}</span></td>
            <td class="dash-node-ping" style="color:${pingColor}">${esc(pingText)}</td>
            <td class="dash-td-right">
              <button type="button" class="dash-use-btn ${isActive ? "is-active" : ""}" data-dash-switch-idx="${i}">${esc(isActive ? t("btn.active") : t("btn.use"))}</button>
            </td>
          </tr>`;
        }).join("");

        dashTbody.querySelectorAll("[data-dash-switch-idx]").forEach((b) => {
          b.addEventListener("click", async () => {
            try {
              await api("/api/vpn/switch", { method: "POST", body: JSON.stringify({ index: Number(b.dataset.dashSwitchIdx) }) });
              toast(t("vpn.pool.switched"));
              refreshAll();
            } catch (e) { toast(e.message, true); }
          });
        });
      }
      applyDashPoolFilters();
    }
  }

  function renderAccounts(data) {
    const banner = document.getElementById("account-conflict-banner");
    const doc = data.doctor || {};
    if (doc.conflicts && doc.conflicts.length > 0) {
      banner.textContent = t("acct.conflict", { conflicts: doc.conflicts.join("; ") });
      banner.classList.remove("hidden");
    } else {
      banner.classList.add("hidden");
    }

    const accessBanner = document.getElementById("accounts-access-banner");
    const access = data.access;
    if (accessBanner) {
      if (access && access.accessible === false && Array.isArray(access.issues) && access.issues.length > 0) {
        const listHtml = access.issues
          .map((it) => `<div><code>${esc(it.path)}</code> — ${esc(it.error)}</div>`)
          .join("");
        accessBanner.innerHTML =
          `<div><strong>${esc(t("acct.accessTitle"))}</strong></div>` +
          `<div style="margin-top:6px">${listHtml}</div>` +
          `<div style="margin-top:8px;opacity:0.95">${esc(t("acct.accessGuide"))}</div>`;
        accessBanner.classList.remove("hidden");
      } else {
        accessBanner.classList.add("hidden");
      }
    }

    const accounts = data.accounts || [];
    const active = data.active || {};
    const activeAcct = accounts.find((a) => a.active);
    const displayName = active.profile_name || (activeAcct && activeAcct.name) || (active.email ? active.email.split("@")[0] : "");
    const displayEmail = active.email || (activeAcct && activeAcct.email) || "";
    const isSignedIn = Boolean(active.signed_in || displayName || displayEmail);

    const avatarEl = document.getElementById("active-avatar");
    const nameEl = document.getElementById("active-name");
    const emailEl = document.getElementById("active-email");
    const pillEl = document.getElementById("active-status-pill");
    const tierEl = document.getElementById("active-tier-pill");
    const quotaStripEl = document.getElementById("active-quota-strip");
    const footerDot = document.getElementById("accounts-footer-dot");
    const footerStatus = document.getElementById("accounts-footer-status");
    const countEl = document.getElementById("accounts-count");

    const activeQuota = active.quota || (activeAcct && activeAcct.quota) || null;

    if (avatarEl) {
      avatarEl.textContent = isSignedIn && displayName ? displayName.charAt(0).toUpperCase() : "-";
    }
    if (nameEl) {
      nameEl.textContent = isSignedIn ? (displayName || displayEmail || t("acct.activeSession")) : t("acct.none");
    }
    if (emailEl) {
      emailEl.textContent = isSignedIn
        ? (displayEmail || t("acct.activeSessionDesc"))
        : t("acct.inactiveDesc");
    }
    if (pillEl) {
      pillEl.textContent = isSignedIn ? t("acct.active") : t("acct.inactive");
      pillEl.classList.toggle("is-active", isSignedIn);
    }
    if (tierEl) {
      if (isSignedIn && activeQuota && activeQuota.tier && activeQuota.tier.name) {
        tierEl.textContent = activeQuota.tier.name;
        tierEl.classList.toggle("is-paid", Boolean(activeQuota.tier.paid));
        tierEl.classList.remove("hidden");
      } else {
        tierEl.classList.add("hidden");
      }
    }
    if (quotaStripEl) {
      if (isSignedIn && activeQuota && activeQuota.groups && activeQuota.groups.length > 0) {
        quotaStripEl.innerHTML = renderQuotaBadges(activeQuota);
        quotaStripEl.classList.remove("hidden");
      } else {
        quotaStripEl.innerHTML = "";
        quotaStripEl.classList.add("hidden");
      }
    }
    if (footerDot) {
      footerDot.classList.toggle("is-active", isSignedIn);
    }
    const dashSaveBtn = document.getElementById("btn-dash-save-account");
    if (dashSaveBtn) {
      dashSaveBtn.classList.toggle("hidden", !(isSignedIn && !(active && active.profile_name)));
    }
    if (footerStatus) {
      footerStatus.textContent = isSignedIn
        ? t("acct.footerSignedIn", { name: displayName || displayEmail })
        : t("acct.footerNone");
    }
    if (countEl) {
      countEl.textContent = t(accounts.length === 1 ? "acct.profilesCountSingular" : "acct.profilesCountPlural", { count: accounts.length });
    }

    const dashAcctList = document.getElementById("dash-accounts-list");
    const dashAcctStatus = document.getElementById("dash-account-status");
    if (dashAcctStatus) {
      dashAcctStatus.textContent = isSignedIn
        ? t("dash.accounts.signedInAs", { name: displayName || displayEmail })
        : t("dash.accounts.none");
    }
    if (dashAcctList) {
      if (accounts.length === 0) {
        dashAcctList.innerHTML = `<div class="dash-empty-acct">${esc(t("dash.accounts.empty"))}</div>`;
      } else {
        dashAcctList.innerHTML = accounts.map((a) => {
          const initial = (a.name || a.email || "?").charAt(0).toUpperCase();
          const dashPills = renderDashQuotaPills(a.quota);
          const isSwitching = switchingAccountName !== null && a.name === switchingAccountName;
          return `<div class="dash-acct-row">
          <div class="dash-acct-left">
            <div class="dash-acct-avatar ${a.active ? "is-active" : ""}">${esc(initial)}</div>
            <div class="dash-acct-info">
              <div class="dash-acct-name-row">
                <span class="dash-acct-name">${esc(a.name)}</span>
                ${a.active ? `<span class="dash-acct-active-tag"><span class="dash-acct-active-dot"></span>${esc(t("acct.active"))}</span>` : ""}
              </div>
              <span class="dash-acct-email">${esc(a.email || "-")}</span>
              ${dashPills}
            </div>
          </div>
          <button type="button" class="dash-acct-btn ${a.active ? "is-active" : ""} ${isSwitching ? "is-switching" : ""}" aria-busy="${isSwitching ? "true" : "false"}" data-dash-acct-switch="${esc(a.name)}">${renderSwitchButtonMarkup(a.active, isSwitching)}</button>
        </div>`;
        }).join("");

        dashAcctList.querySelectorAll("[data-dash-acct-switch]").forEach((b) => {
          b.addEventListener("click", async () => {
            if (b.classList.contains("is-active") || accountOpInFlight) return;
            await switchAccountProfile(b.dataset.dashAcctSwitch);
          });
        });
      }
    }

    const tbody = document.getElementById("accounts-body");
    if (accounts.length === 0) {
      tbody.innerHTML = `<tr class="acct-empty-row"><td colspan="6">${esc(t("acct.empty"))}</td></tr>`;
      return;
    }

    tbody.innerHTML = accounts.map((a) => {
      const initial = (a.name || a.email || "?").charAt(0).toUpperCase();
      const tierBadge = (a.quota && a.quota.tier && a.quota.tier.name)
        ? `<span class="acct-tier-mini ${a.quota.tier.paid ? "is-paid" : ""}">${esc(a.quota.tier.name)}</span>`
        : "";
      const isSwitching = switchingAccountName !== null && a.name === switchingAccountName;
      return `<tr class="${a.active ? "is-active-row" : ""}">
      <td>
        <div class="acct-name-cell">
          <div class="acct-row-avatar ${a.active ? "is-active" : ""}">${esc(initial)}</div>
          <div class="acct-name-meta">
            <span class="acct-cell-name">${esc(a.name)}</span>
            ${tierBadge}
          </div>
        </div>
      </td>
      <td><span class="acct-cell-email">${esc(a.email || "-")}</span></td>
      <td>${renderQuotaCell(a.quota)}</td>
      <td><span class="acct-cell-saved" title="${esc(a.saved_at || "")}">${esc(formatSavedAt(a.saved_at))}</span></td>
      <td>
        <span class="acct-status-pill ${a.active ? "is-active" : ""}">${esc(a.active ? t("acct.active") : t("acct.saved"))}</span>
      </td>
      <td class="acct-td-right">
        <div class="acct-row-actions">
          <button type="button" class="acct-btn-switch ${a.active ? "is-active" : ""} ${isSwitching ? "is-switching" : ""}" aria-busy="${isSwitching ? "true" : "false"}" data-acct-switch="${esc(a.name)}">${renderSwitchButtonMarkup(a.active, isSwitching)}</button>
          <button type="button" class="acct-btn-delete" data-acct-del="${esc(a.name)}">${esc(t("btn.delete"))}</button>
        </div>
      </td>
    </tr>`;
    }).join("");

    tbody.querySelectorAll("[data-acct-switch]").forEach((b) => {
      b.addEventListener("click", async () => {
        if (b.classList.contains("is-active") || accountOpInFlight) return;
        await switchAccountProfile(b.dataset.acctSwitch);
      });
    });
    tbody.querySelectorAll("[data-acct-del]").forEach((b) => {
      b.addEventListener("click", async () => {
        if (accountOpInFlight) return;
        const name = b.dataset.acctDel;
        if (!window.confirm(`Delete saved account "${name}"?`)) return;
        accountOpInFlight = true;
        accountsRenderVersion++;
        setAccountButtonsDisabled(true);
        try {
          await api("/api/accounts/delete", { method: "POST", body: JSON.stringify({ name }) });
          toast(t("acct.deleted", { name }));
          await refreshAll();
        } catch (e) { toast(e.message, true); }
        finally {
          accountOpInFlight = false;
          setAccountButtonsDisabled(false);
        }
      });
    });
    if (accountOpInFlight) {
      setAccountButtonsDisabled(true);
    }
  }

  // Event bindings
  document.getElementById("btn-refresh").addEventListener("click", () => refreshAll({ forceQuota: true }));
  document.getElementById("btn-shutdown").addEventListener("click", async () => {
    monitorState.userInitiatedShutdown = true;
    try {
      await api("/api/shutdown", { method: "POST" });
      stopHealthMonitoring();
      toast(t("toast.shuttingDown"));
    } catch (e) {
      monitorState.userInitiatedShutdown = false;
      toast(e.message, true);
    }
  });
  document.getElementById("btn-proxy-enable").addEventListener("click", async () => {
    try { await api("/api/proxy/enable", { method: "POST", body: JSON.stringify({ launch: false }) }); toast(t("toast.proxyEnabled")); refreshAll(); } catch (e) { toast(e.message, true); }
  });
  document.getElementById("btn-proxy-disable").addEventListener("click", async () => {
    monitorState.userInitiatedProxyStop = true;
    try { await api("/api/proxy/disable", { method: "POST" }); toast(t("toast.proxyDisabled")); refreshAll(); } catch (e) { monitorState.userInitiatedProxyStop = false; toast(e.message, true); }
  });
  const sysProxyBtn = document.getElementById("btn-sysproxy-toggle");
  if (sysProxyBtn) {
    sysProxyBtn.addEventListener("click", async () => {
      sysProxyBtn.disabled = true;
      try {
        if (window.__sysProxyActive) {
          await api("/api/system-proxy/disable", { method: "POST" });
          toast(t("toast.sysProxyDisabled"));
        } else {
          await api("/api/system-proxy/enable", { method: "POST" });
          toast(t("toast.sysProxyEnabled"));
        }
        await refreshAll();
      } catch (e) {
        toast(e.message, true);
      } finally {
        sysProxyBtn.disabled = false;
      }
    });
  }
  const appLaunchBtn = document.getElementById("btn-app-launch");
  appLaunchBtn.addEventListener("click", async () => {
    if (window.__agyReadiness?.state === "blocked") {
      toast(t("dash.ready.launchWarnToast", { reason: window.__agyReadiness.reason }), true);
    }
    appLaunchBtn.disabled = true;
    try { await api("/api/app/launch", { method: "POST" }); toast(t("toast.launchedAgy")); await refreshAll(); } catch (e) { toast(e.message, true); } finally { appLaunchBtn.disabled = false; }
  });
  document.getElementById("btn-copy-cli-cmd")?.addEventListener("click", async () => {
    const cmd = document.getElementById("dash-cli-exec-cmd")?.textContent?.trim() || "agyconnect exec -- agy";
    await copyText(cmd);
    toast(t("toast.cliCmdCopied"));
  });
  function renderIPReport(res) {
    const el = document.getElementById("ip-report");
    const diagBadge = document.getElementById("diag-probe-badge");
    const diagBadgeText = document.getElementById("diag-probe-badge-text");
    const diagGeo = document.getElementById("diag-probe-geo");
    const diagPills = document.getElementById("diag-probe-pills");
    const diagFooter = document.getElementById("diag-footer-status");
    const dashExitIp = document.getElementById("dash-exit-ip");
    const dashExitLat = document.getElementById("dash-exit-latency");
    const dashExitOrg = document.getElementById("dash-exit-org");
    const dashHealthDot = document.getElementById("dash-health-dot");
    const dashHealthText = document.getElementById("dash-health-text");
    const wizardBtn = document.getElementById("btn-start-wizard");

    window.__lastIPReport = res;
    if (res && !res.error) {
      writeSessionJSON("agy_cache_ip", res);
    }
    evaluateIPAlerts(res);
    if (!res || res.error) {
      const rawErr = (res && res.error) || "";
      const isUnauth = /^unauthorized$/i.test(rawErr.trim());
      const errMsg = isUnauth ? t("auth.sessionExpired") : (rawErr || t("probe.failed"));
      if (el) el.innerHTML = `<span class="badge bad">${esc(t("probe.errorBadge"))}</span> ${esc(errMsg)}`;
      if (diagBadge) diagBadge.className = "diag-status-pill is-bad";
      if (diagBadgeText) diagBadgeText.textContent = t("probe.errorBadge");
      if (diagGeo) diagGeo.textContent = errMsg;
      if (diagPills) diagPills.innerHTML = "";
      if (dashHealthDot) dashHealthDot.className = "dash-health-dot is-err";
      if (dashHealthText) dashHealthText.textContent = isUnauth ? errMsg : t("dash.health.failed", { err: errMsg });
      if (wizardBtn) wizardBtn.classList.remove("hidden");
      updateAlertBanner();
      return;
    }
    const st = res.status || "error";
    if (st === "ok") {
      setTimeout(maybeTriggerStarPrompt, 600);
    }
    if (wizardBtn) wizardBtn.classList.toggle("hidden", window.__dashVpnRunning || isDirectIPClean());
    let badgeCls = "bad";
    let summary = t("probe.connFailed");
    if (st === "ok") {
      badgeCls = "ok";
      summary = t("probe.okSummary");
    } else if (st === "blocked") {
      summary = t("probe.blockedSummary");
    } else if (st === "reachable") {
      badgeCls = "muted";
      summary = t("probe.reachableSummary");
    }
    if (res.err) summary += ` (${res.err})`;

    const geo = res.geo || {};
    const cc = String(geo.country_code || "").trim().toUpperCase();
    const flag = /^[A-Z]{2}$/.test(cc)
      ? String.fromCodePoint(0x1F1E6 + cc.charCodeAt(0) - 65, 0x1F1E6 + cc.charCodeAt(1) - 65)
      : "";
    if (geo.ip) {
      window.__lastExitIP = geo.ip;
      const exitEl = document.getElementById("dash-exit-ip");
      if (exitEl) exitEl.textContent = geo.ip;
    }
    const tags = [];
    if (geo.is_datacenter) tags.push(t("probe.tagDatacenter"));
    if (geo.is_ipv6) tags.push(t("probe.tagIpv6"));
    if (geo.is_restricted) tags.push(t("probe.tagRestricted"));
    const geoLine = geo.ip
      ? `${esc(geo.ip)} — ${esc(geo.country || geo.country_code || t("probe.unknown"))} (${esc(geo.country_code || "-")})${geo.org ? " · " + esc(geo.org) : ""}${tags.length ? " [" + esc(tags.join(", ")) + "]" : ""}`
      : t("probe.unknown");

    const probes = res.probe_results || {};
    const probeDetails = res.probe_details || {};
    const expected = { "cloudcode-pa": 401, "daily-cloudcode-pa": 401, "daily-sandbox": 401, "ag-updater": 200 };
    const probeKeys = Object.keys(probes);
    let okCount = 0;
    const failedDetails = [];
    const probeItems = probeKeys.map((k) => {
      const code = probes[k];
      const d = probeDetails[k] || {};
      const ok = typeof d.ok === "boolean" ? d.ok : (expected[k] ? code === expected[k] : code < 500 && code !== 403);
      if (ok) okCount++;
      const tipParts = [];
      if (d.latency_ms) tipParts.push(`${d.latency_ms}ms`);
      if (d.content_type) tipParts.push(d.content_type);
      if (d.reason) tipParts.push(d.reason);
      if (d.body_snippet) tipParts.push(d.body_snippet);
      const tipAttr = tipParts.length ? ` title="${esc(tipParts.join(" · "))}"` : "";
      if (!ok) {
        const why = d.reason || d.err || (expected[k] ? `HTTP ${code} (expected ${expected[k]})` : `HTTP ${code}`);
        const extra = d.body_snippet ? ` — ${d.body_snippet}` : "";
        failedDetails.push(`<div><code>${esc(k)}</code>: ${esc(why)}${esc(extra)}</div>`);
      }
      return { k, code, ok, tipAttr };
    });
    const probeLine = probeItems.map((p) =>
      `<span class="badge ${p.ok ? "ok" : "bad"}"${p.tipAttr}>${esc(p.k)}: ${esc(p.code)} ${p.ok ? "✓" : "✗"}</span>`
    ).join(" ");

    if (el) {
      el.innerHTML =
        `<div><span class="badge ${badgeCls}">${esc(st.toUpperCase())}</span> <b>${esc(summary)}</b></div>` +
        `<div>${esc(t("probe.exitIpLabel"))}: <b>${geoLine}</b> · ${esc(t("probe.latencyLabel"))}: <b>${esc(res.latency_ms || 0)} ms</b></div>` +
        (probeLine ? `<div style="margin-top:6px">${probeLine}</div>` : "") +
        (failedDetails.length ? `<div class="muted" style="margin-top:6px;font-size:12px;line-height:1.45">${failedDetails.join("")}</div>` : "");
    }

    if (dashExitIp) {
      dashExitIp.textContent = geo.ip ? geo.ip : t("probe.unknown");
    }
    if (dashExitLat) {
      const lat = Number(res.latency_ms || 0);
      dashExitLat.textContent = lat ? `${lat} ms` : "-";
      dashExitLat.className = "dash-ping-badge" + (lat && lat < 800 ? " is-good" : "");
    }
    if (dashExitOrg) {
      const countryName = geo.country || geo.country_code || t("probe.unknown");
      const countryStr = cc ? `${countryName} (${cc})` : countryName;
      window.__lastExitOrg = flag ? `${flag} ${countryStr}` : countryStr;
      dashExitOrg.textContent = window.__lastExitOrg;
    }
    const dashProviderEl = document.getElementById("dash-exit-provider");
    if (dashProviderEl) {
      dashProviderEl.textContent = geo.org || t("dash.vpn.unknownIsp");
    }
    const dashRouteEl = document.getElementById("dash-exit-route");
    if (dashRouteEl) {
      dashRouteEl.textContent = window.__dashVpnRunning ? t("dash.vpn.vpnExit") : t("dash.vpn.directExit");
    }
    if (dashHealthDot) {
      dashHealthDot.className = "dash-health-dot " + (st === "ok" ? "is-ok" : (st === "reachable" ? "is-warn" : "is-err"));
    }
    if (dashHealthText) {
      dashHealthText.textContent = probeKeys.length
        ? t("dash.health.summary", { state: st === "ok" ? t("dash.health.reachable") : st, ok: okCount, total: probeKeys.length })
        : summary;
    }

    const allProbesOk = probeKeys.length > 0 && okCount === probeKeys.length;
    if (diagBadge) {
      diagBadge.className = "diag-status-pill " + (allProbesOk ? "is-ok" : "is-bad");
    }
    if (diagBadgeText) {
      diagBadgeText.textContent = probeKeys.length ? t("diag.probeOkCount", { ok: okCount, total: probeKeys.length }) : st.toUpperCase();
    }
    if (diagGeo) {
      diagGeo.textContent = geo.ip
        ? `${geo.ip} — ${geo.country || geo.country_code || t("probe.unknown")} (${geo.country_code || "-"})${geo.org ? " · " + geo.org : ""} · ${res.latency_ms || 0} ms`
        : summary;
    }
    if (diagPills) {
      diagPills.innerHTML = probeItems.map((p) =>
        `<span class="diag-probe-chip ${p.ok ? "is-ok" : "is-bad"}"${p.tipAttr}>${esc(p.k)}: ${esc(p.code)} ${p.ok ? "✓" : "✗"}</span>`
      ).join("") + (failedDetails.length ? `<div class="muted" style="width:100%;margin-top:6px;font-size:12px;line-height:1.45">${failedDetails.join("")}</div>` : "");
    }
    if (diagFooter && probeKeys.length) {
      window.__diagProbeFooterSet = true;
      diagFooter.textContent = t("diag.probeCompleted", { ok: okCount, total: probeKeys.length, ms: res.latency_ms || 0 });
    }
    if (window.__lastStatus) {
      renderStatus(window.__lastStatus);
    } else {
      updateAlertBanner();
    }
  }

  async function runEndpointProbe() {
    const out = document.getElementById("ip-report");
    const diagBadgeText = document.getElementById("diag-probe-badge-text");
    const diagGeo = document.getElementById("diag-probe-geo");
    if (out) out.textContent = t("diag.probeProbing");
    if (diagBadgeText) diagBadgeText.textContent = t("diag.probeProbing");
    if (diagGeo) diagGeo.textContent = t("diag.probeProbingDesc");
    try {
      const res = await api("/api/ip/check", { method: "POST" });
      renderIPReport(res);
    } catch (e) {
      renderIPReport({ error: e.message });
    }
  }

  document.getElementById("btn-check-ip").addEventListener("click", runEndpointProbe);
  const reprobeBtn = document.getElementById("btn-reprobe");
  if (reprobeBtn) reprobeBtn.addEventListener("click", runEndpointProbe);
  const dashReprobeBtn = document.getElementById("btn-dash-reprobe");
  if (dashReprobeBtn) dashReprobeBtn.addEventListener("click", runEndpointProbe);

  const dashVpnBtn = document.getElementById("btn-dash-vpn-connect");
  if (dashVpnBtn) {
    dashVpnBtn.addEventListener("click", async () => {
      const wasRunning = !!window.__dashVpnRunning;
      if (!wasRunning && !window.__xrayInstalled) {
        toast(t("vpn.xrayRequired") || "Install Xray first in the VPN tab.", true);
        activateTab("vpn");
        return;
      }
      dashVpnBtn.disabled = true;
      dashVpnBtn.textContent = wasRunning ? t("dash.vpn.disconnecting") : t("dash.vpn.connecting");
      try {
        if (wasRunning) {
          monitorState.userInitiatedVpnDisconnect = true;
          await api("/api/vpn/disconnect", { method: "POST" });
          window.__lastIPReport = null;
          toast(t("vpn.pool.disconnected"));
        } else {
          await api("/api/vpn/connect", { method: "POST" });
          window.__lastIPReport = null;
          toast(t("vpn.pool.connectingTop"));
        }
        window.__lastExitOrg = "";
        const dashProviderEl = document.getElementById("dash-exit-provider");
        if (dashProviderEl) dashProviderEl.textContent = "-";
        const dashRouteEl = document.getElementById("dash-exit-route");
        if (dashRouteEl) dashRouteEl.textContent = "-";
        await refreshAll();
        if (wasRunning || window.__lastStatus?.vpn_runtime?.running) {
          runEndpointProbe();
        }
      } catch (e) {
        monitorState.userInitiatedVpnDisconnect = false;
        toast(e.message, true);
      } finally {
        dashVpnBtn.disabled = false;
      }
    });
  }

  const dashScanMode = document.getElementById("dash-scan-mode");
  const dashScanInputWrap = document.getElementById("dash-scan-input-wrap");
  const dashScanInput = document.getElementById("dash-scan-input");
  const tabScanMode = document.getElementById("scan-mode");
  const tabScanInput = document.getElementById("scan-input");

  if (dashScanMode) {
    if (dashScanInputWrap) dashScanInputWrap.classList.toggle("hidden", dashScanMode.value !== "paste");
    dashScanMode.addEventListener("change", () => {
      const mode = dashScanMode.value;
      if (dashScanInputWrap) dashScanInputWrap.classList.toggle("hidden", mode !== "paste");
      if (tabScanMode) {
        tabScanMode.value = mode;
        tabScanMode.dispatchEvent(new Event("change"));
      }
      if (mode === "paste") {
        dashScanInput?.focus();
      }
    });
  }
  if (dashScanInput && tabScanInput) {
    dashScanInput.addEventListener("input", () => {
      tabScanInput.value = dashScanInput.value;
    });
    dashScanInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        document.getElementById("btn-dash-scan")?.click();
      }
    });
  }

  const dashAddAcctBtn = document.getElementById("btn-dash-add-account");
  if (dashAddAcctBtn) {
    dashAddAcctBtn.addEventListener("click", async () => {
      if (dashAddAcctBtn.disabled) return;
      dashAddAcctBtn.disabled = true;
      try {
        await api("/api/accounts/add/begin", { method: "POST" });
        document.getElementById("add-account-modal").classList.remove("hidden");
      } catch (e) { toast(e.message, true); }
      finally { dashAddAcctBtn.disabled = false; }
    });
  }

  const dashScanBtn = document.getElementById("btn-dash-scan");
  if (dashScanBtn) {
    dashScanBtn.addEventListener("click", () => {
      const scanStopBtn = document.getElementById("btn-scan-stop");
      const scanStartBtn = document.getElementById("btn-scan-start");
      if (scanStopBtn && !scanStopBtn.classList.contains("hidden")) {
        scanStopBtn.click();
        return;
      }
      if (!window.__xrayInstalled) {
        toast(t("vpn.xrayRequired") || "Install Xray first in the VPN tab.", true);
        activateTab("vpn");
        return;
      }
      if (dashScanMode) {
        const mode = dashScanMode.value;
        if (tabScanMode) {
          tabScanMode.value = mode;
          tabScanMode.dispatchEvent(new Event("change"));
        }
        if (mode === "paste") {
          const val = (dashScanInput?.value || tabScanInput?.value || "").trim();
          if (!val) {
            toast(t("toast.pasteScanFirst"), true);
            dashScanInput?.focus();
            return;
          }
          if (tabScanInput) tabScanInput.value = val;
        }
      }
      if (scanStartBtn) {
        scanStartBtn.click();
      }
    });
  }

  document.getElementById("scan-mode").addEventListener("change", (e) => {
    document.getElementById("scan-input").classList.toggle("hidden", e.target.value !== "paste");
    document.getElementById("scan-source").classList.toggle("hidden", e.target.value !== "free");
  });
  function updateScanProgress(state, done, total, okCount, errMsg) {
    const progressEl = document.getElementById("scan-progress");
    const barEl = document.getElementById("scan-progress-bar");
    const dashCountEl = document.getElementById("dash-pool-count");
    const dashScanText = document.getElementById("dash-scan-btn-text");
    const isRunning = state === "running";
    const isError = state === "error";
    const stateKeyMap = {
      idle: "vpn.scanner.idle",
      running: "vpn.scanner.running",
      done: "vpn.scanner.done",
      stopped: "vpn.scanner.stopped",
      error: "vpn.scanner.error",
    };
    const label = state ? t(stateKeyMap[state] || "vpn.scanner.idle") : t("vpn.scanner.idle");
    if (progressEl) {
      progressEl.textContent = isError && errMsg
        ? t("vpn.scanner.errorMsg", { err: errMsg })
        : (total ? t("vpn.scanner.progress", { state: label, done, total, ok: okCount || 0 }) : label);
      progressEl.classList.toggle("is-running", isRunning);
      progressEl.classList.toggle("is-error", isError);
    }
    if (dashCountEl) {
      dashCountEl.classList.toggle("is-running", isRunning);
      dashCountEl.classList.toggle("is-error", isError);
      if (isRunning) {
        dashCountEl.textContent = total ? t("dash.pool.scanningProgress", { done, total, ok: okCount || 0 }) : t("dash.pool.scanning");
      } else if (isError && errMsg) {
        dashCountEl.textContent = t("dash.pool.scanFailed", { err: errMsg });
      }
    }
    if (dashScanText) {
      dashScanText.textContent = isRunning ? t("dash.pool.stop") : t("dash.pool.scan");
    }
    if (barEl) {
      const pct = total > 0 ? Math.min(100, Math.max(0, Math.round((done / total) * 100))) : 0;
      barEl.style.width = `${pct}%`;
    }
  }

  let scanTimer = null;
  document.getElementById("btn-scan-start").addEventListener("click", async () => {
    try {
      const mode = document.getElementById("scan-mode").value;
      const source = document.getElementById("scan-source").value;
      const input = document.getElementById("scan-input").value;
      const antiDpi = document.getElementById("scan-antidpi").checked;
      const connect = document.getElementById("scan-connect").checked;
      await api("/api/vpn/scan", { method: "POST", body: JSON.stringify({ mode, source, input, anti_dpi: antiDpi, connect }) });
      toast(t("toast.scanStarted"));
      document.getElementById("btn-scan-start").classList.add("hidden");
      document.getElementById("btn-scan-stop").classList.remove("hidden");
      updateScanProgress("running", 0, 0, 0);
      if (scanTimer) clearInterval(scanTimer);
      scanTimer = setInterval(async () => {
        try {
          const st = await api("/api/vpn/scan/status");
          updateScanProgress(st.state, st.done || 0, st.total || 0, st.ok_count || 0, st.error || "");
          if (st.state !== "running") {
            clearInterval(scanTimer);
            document.getElementById("btn-scan-stop").classList.add("hidden");
            document.getElementById("btn-scan-start").classList.remove("hidden");
            if (st.state === "error") {
              toast(st.error || t("toast.scanFailed"), true);
            } else if (st.state === "done") {
              toast(t("toast.scanFinished", { ok: st.ok_count || 0 }));
            }
            await refreshAll();
            if (st.state === "error" && st.error) {
              const dashCountEl = document.getElementById("dash-pool-count");
              if (dashCountEl) {
                dashCountEl.classList.add("is-error");
                dashCountEl.textContent = t("dash.pool.scanFailed", { err: st.error });
              }
            }
          }
        } catch (pollErr) {
          clearInterval(scanTimer);
          document.getElementById("btn-scan-stop").classList.add("hidden");
          document.getElementById("btn-scan-start").classList.remove("hidden");
          toast(t("toast.scanStatusError", { err: pollErr.message }), true);
        }
      }, 1000);
    } catch (e) { toast(e.message, true); }
  });
  document.getElementById("btn-scan-stop").addEventListener("click", async () => {
    try {
      await api("/api/vpn/scan/stop", { method: "POST" });
      if (scanTimer) clearInterval(scanTimer);
      updateScanProgress("stopped", 0, 0, 0);
      document.getElementById("btn-scan-stop").classList.add("hidden");
      document.getElementById("btn-scan-start").classList.remove("hidden");
      const progressEl = document.getElementById("scan-progress");
      if (progressEl) {
        progressEl.textContent = t("vpn.scanner.stopped");
        progressEl.classList.remove("is-running");
      }
      toast(t("toast.scanStopped"));
      refreshAll();
    } catch (e) { toast(e.message, true); }
  });

  document.querySelectorAll(".vpn-filter-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      activeProtoFilter = btn.dataset.protoFilter || "all";
      document.querySelectorAll(".vpn-filter-btn").forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
      applyPoolFilters();
    });
  });

  const poolSearchInput = document.getElementById("input-pool-search");
  if (poolSearchInput) {
    poolSearchInput.addEventListener("input", (e) => {
      poolSearchQuery = (e.target.value || "").trim().toLowerCase();
      applyPoolFilters();
    });
  }

  const copyExclusionBtn = document.getElementById("btn-copy-exclusion");
  if (copyExclusionBtn) {
    copyExclusionBtn.addEventListener("click", async () => {
      const target = window.__xrayPath || "xray";
      await copyText(target);
      toast(t("vpn.pool.copiedExclusion", { path: target }));
    });
  }
  document.getElementById("btn-vpn-connect").addEventListener("click", async () => {
    try {
      await api("/api/vpn/connect", { method: "POST" });
      window.__lastIPReport = null;
      window.__lastExitOrg = "";
      const dashProviderEl = document.getElementById("dash-exit-provider");
      if (dashProviderEl) dashProviderEl.textContent = "-";
      const dashRouteEl = document.getElementById("dash-exit-route");
      if (dashRouteEl) dashRouteEl.textContent = "-";
      toast(t("vpn.pool.connecting"));
      await refreshAll();
    } catch (e) { toast(e.message, true); }
  });
  document.getElementById("btn-vpn-disconnect").addEventListener("click", async () => {
    const disBtn = document.getElementById("btn-vpn-disconnect");
    if (disBtn) {
      disBtn.disabled = true;
      disBtn.textContent = t("dash.vpn.disconnecting");
    }
    monitorState.userInitiatedVpnDisconnect = true;
    try {
      await api("/api/vpn/disconnect", { method: "POST" });
      window.__lastIPReport = null;
      toast(t("vpn.pool.disconnected"));
      window.__lastExitOrg = "";
      await refreshAll();
      runEndpointProbe();
    } catch (e) {
      monitorState.userInitiatedVpnDisconnect = false;
      toast(e.message, true);
    } finally {
      if (disBtn) {
        disBtn.disabled = false;
        disBtn.textContent = t("vpn.btn.disconnect");
      }
    }
  });
  document.getElementById("btn-vpn-clear").addEventListener("click", async () => {
    try { await api("/api/vpn/clear", { method: "POST" }); toast(t("vpn.pool.cleared")); refreshAll(); } catch (e) { toast(e.message, true); }
  });

  document.getElementById("btn-account-save").addEventListener("click", async () => {
    if (accountOpInFlight) return;
    accountOpInFlight = true;
    accountsRenderVersion++;
    setAccountButtonsDisabled(true);
    try {
      const name = document.getElementById("save-account-name").value;
      await api("/api/accounts/save", { method: "POST", body: JSON.stringify({ name }) });
      toast(t("acct.savedToast"));
      await refreshAll();
    } catch (e) { toast(e.message, true); }
    finally {
      accountOpInFlight = false;
      setAccountButtonsDisabled(false);
    }
  });
  const dashSaveAcctBtn = document.getElementById("btn-dash-save-account");
  if (dashSaveAcctBtn) {
    dashSaveAcctBtn.addEventListener("click", async () => {
      if (accountOpInFlight) return;
      accountOpInFlight = true;
      accountsRenderVersion++;
      setAccountButtonsDisabled(true);
      dashSaveAcctBtn.disabled = true;
      try {
        await api("/api/accounts/save", { method: "POST", body: JSON.stringify({ name: "" }) });
        toast(t("acct.savedToast"));
        await refreshAll();
      } catch (e) { toast(e.message, true); }
      finally {
        accountOpInFlight = false;
        setAccountButtonsDisabled(false);
        dashSaveAcctBtn.disabled = false;
      }
    });
  }
  const addAcctBtn = document.getElementById("btn-account-add");
  addAcctBtn.addEventListener("click", async () => {
    if (addAcctBtn.disabled) return;
    addAcctBtn.disabled = true;
    try {
      await api("/api/accounts/add/begin", { method: "POST" });
      document.getElementById("add-account-modal").classList.remove("hidden");
    } catch (e) { toast(e.message, true); }
    finally { addAcctBtn.disabled = false; }
  });
  const addFinishBtn = document.getElementById("btn-add-finish");
  addFinishBtn.addEventListener("click", async () => {
    if (addFinishBtn.disabled) return;
    addFinishBtn.disabled = true;
    try {
      const nameEl = document.getElementById("add-account-name");
      const name = nameEl ? nameEl.value : "";
      await api("/api/accounts/add/finish", { method: "POST", body: JSON.stringify({ name }) });
      if (nameEl) nameEl.value = "";
      document.getElementById("add-account-modal").classList.add("hidden");
      toast(t("acct.addedToast"));
      refreshAll();
    } catch (e) { toast(e.message, true); }
    finally { addFinishBtn.disabled = false; }
  });
  const addCancelBtn = document.getElementById("btn-add-cancel");
  addCancelBtn.addEventListener("click", async () => {
    if (addCancelBtn.disabled) return;
    addCancelBtn.disabled = true;
    try {
      await api("/api/accounts/add/cancel", { method: "POST" });
      document.getElementById("add-account-modal").classList.add("hidden");
      toast(t("acct.restoredToast"));
      refreshAll();
    } catch (e) {
      toast(e.message, true);
      if (String(e.message || "").toLowerCase().includes("no pending") || String(e.message || "").toLowerCase().includes("not found")) {
        document.getElementById("add-account-modal").classList.add("hidden");
      }
    }
    finally { addCancelBtn.disabled = false; }
  });
  const addCloseBtn = document.getElementById("btn-add-close");
  if (addCloseBtn) {
    addCloseBtn.addEventListener("click", () => {
      document.getElementById("add-account-modal").classList.add("hidden");
    });
  }
  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape") {
      const modal = document.getElementById("add-account-modal");
      if (modal && !modal.classList.contains("hidden")) {
        modal.classList.add("hidden");
      }
    }
  });
  function quotaRefreshIssue(quota) {
    if (!quota) return null;
    const raw = (quota.refresh_error || quota.error || "").trim();
    if (!raw) return null;
    const deferred = /OAuth refresh deferred while Antigravity is running/i.test(raw);
    return {
      raw,
      deferred,
      display: deferred ? t("acct.refreshDeferred") : raw,
    };
  }

  function notifyQuotaRefreshOutcome(res) {
    const snapshots = [];
    for (const a of (res?.accounts || [])) {
      if (a?.quota) snapshots.push(a.quota);
    }
    if (res?.active?.signed_in && !res.active.profile_name && res.active.quota) {
      snapshots.push(res.active.quota);
    }
    if (snapshots.length === 0) {
      toast(t("acct.quotaRefreshed"));
      return;
    }
    let failedCount = 0;
    let deferredCount = 0;
    for (const q of snapshots) {
      const issue = quotaRefreshIssue(q);
      if (issue || q.reauth_required) {
        failedCount++;
        if (issue?.deferred) deferredCount++;
      }
    }
    if (failedCount === 0) {
      toast(t("acct.quotaRefreshed"));
    } else if (deferredCount === snapshots.length) {
      toast(t("acct.refreshDeferred"), true);
    } else if (deferredCount > 0) {
      toast(t("acct.quotaPartialDeferred"), true);
    } else {
      toast(t("acct.quotaSomeFailed"), true);
    }
  }

  const refreshQuotaBtn = document.getElementById("btn-refresh-quota");
  if (refreshQuotaBtn) {
    refreshQuotaBtn.addEventListener("click", async () => {
      if (accountOpInFlight) return;
      const reqVer = accountsRenderVersion;
      refreshQuotaBtn.disabled = true;
      refreshQuotaBtn.textContent = t("acct.refreshingQuota");
      try {
        const res = await api("/api/accounts/quota", { method: "POST", body: JSON.stringify({}) });
        if (reqVer !== accountsRenderVersion || accountOpInFlight) return;
        lastAutoQuotaAt = Date.now();
        try { sessionStorage.setItem("agy_last_quota_at", String(lastAutoQuotaAt)); } catch {}
        accountsRenderVersion++;
        applyAccountsSnapshot(res);
        notifyQuotaRefreshOutcome(res);
        await refreshAll({ skipAccounts: true, skipQuota: true });
      } catch (e) {
        if (reqVer === accountsRenderVersion && !accountOpInFlight) toast(e.message, true);
      } finally {
        refreshQuotaBtn.disabled = false;
        refreshQuotaBtn.textContent = t("acct.refreshQuota");
      }
    });
  }

  function formatResetCountdown(isoStr) {
    if (!isoStr) return "";
    const target = Date.parse(isoStr);
    if (Number.isNaN(target)) return "";
    const diffMs = target - Date.now();
    if (diffMs <= 0) return "now";
    const totalMin = Math.floor(diffMs / 60000);
    const days = Math.floor(totalMin / 1440);
    const hours = Math.floor((totalMin % 1440) / 60);
    const mins = totalMin % 60;
    if (days > 0) return `${days}d ${hours}h`;
    if (hours > 0) return `${hours}h ${mins}m`;
    return `${mins}m`;
  }

  function quotaLevelClass(pct) {
    if (pct >= 50) return "is-high";
    if (pct >= 20) return "is-mid";
    return "is-low";
  }

  function shortGroupLabel(group) {
    if (group.id === "gemini") return "Gemini";
    if (group.id === "third_party") return "Claude/GPT";
    if (group.id === "argon") return "Argon";
    return group.name || group.id;
  }

  function needsVerificationWarning(quota) {
    if (!quota || quota.reauth_required || !quota.groups || quota.groups.length === 0) return false;
    if (quota.verification_warning) return true;
    for (const g of quota.groups) {
      for (const b of (g.buckets || [])) {
        if ((b.window || "").toLowerCase() === "weekly") return false;
      }
    }
    return true;
  }

  function renderQuotaBadges(quota) {
    if (!quota || !quota.groups) return "";
    const chips = [];
    for (const g of quota.groups) {
      const label = shortGroupLabel(g);
      for (const b of (g.buckets || [])) {
        const pct = Math.max(0, Math.min(100, b.remaining_percent ?? Math.round((b.remaining_fraction || 0) * 100)));
        const cd = formatResetCountdown(b.reset_at);
        chips.push(`<div class="acct-quota-chip ${quotaLevelClass(pct)}">
          <span class="acct-quota-chip-label">${esc(label)} ${esc(b.window || "")}</span>
          <span class="acct-quota-chip-pct">${pct}%</span>
          ${cd ? `<span class="acct-quota-chip-reset">${esc(t("acct.resetIn", { time: cd }))}</span>` : ""}
        </div>`);
      }
    }
    if (needsVerificationWarning(quota)) {
      chips.push(`<div class="acct-quota-chip is-warn">
        <span class="acct-quota-chip-warn">⚠ ${esc(t("acct.verifyWarning"))}</span>
      </div>`);
    }
    const issue = quotaRefreshIssue(quota);
    if (issue) {
      const label = issue.deferred ? issue.display : t("acct.cachedRefreshFailed", { err: issue.display });
      chips.push(`<div class="acct-quota-chip is-warn" title="${esc(issue.raw)}">
        <span class="acct-quota-chip-warn">⚠ ${esc(label)}</span>
      </div>`);
    }
    return chips.join("");
  }

  function renderDashQuotaPills(quota) {
    if (!quota) return "";
    if (quota.reauth_required) {
      return `<div class="dash-quota-pills"><span class="dash-quota-pill is-low">${esc(t("acct.reauthRequired"))}</span></div>`;
    }
    if (!quota.groups || quota.groups.length === 0) return "";
    const pills = [];
    for (const g of quota.groups) {
      const shortName = g.id === "gemini" ? "Gem" : (g.id === "third_party" ? "C/G" : (g.name || g.id));
      for (const b of (g.buckets || [])) {
        const pct = Math.max(0, Math.min(100, b.remaining_percent ?? Math.round((b.remaining_fraction || 0) * 100)));
        const win = b.window ? ` ${esc(b.window)}` : "";
        pills.push(`<span class="dash-quota-pill ${quotaLevelClass(pct)}">${esc(shortName)}${win} ${pct}%</span>`);
      }
    }
    if (needsVerificationWarning(quota)) {
      pills.push(`<span class="dash-quota-pill is-warn" title="${esc(t("acct.verifyWarning"))}">⚠ ${esc(t("acct.verifyWarningShort"))}</span>`);
    }
    const issue = quotaRefreshIssue(quota);
    if (issue) {
      const msg = issue.deferred ? issue.display : t("acct.cachedRefreshFailed", { err: issue.display });
      pills.push(`<span class="dash-quota-pill is-warn" title="${esc(issue.raw)}">⚠ ${esc(msg)}</span>`);
    }
    if (pills.length === 0) return "";
    return `<div class="dash-quota-pills">${pills.join("")}</div>`;
  }

  function renderQuotaCell(quota) {
    if (!quota) {
      return `<span class="acct-quota-muted">${esc(t("acct.noQuota"))}</span>`;
    }
    if (quota.reauth_required) {
      return `<span class="acct-quota-err">${esc(t("acct.reauthRequired"))}</span>`;
    }
    if (quota.error && (!quota.groups || quota.groups.length === 0)) {
      const issue = quotaRefreshIssue(quota);
      return `<span class="acct-quota-err" title="${esc(quota.error)}">${esc(issue ? issue.display : quota.error)}</span>`;
    }
    const rows = [];
    for (const g of (quota.groups || [])) {
      const label = shortGroupLabel(g);
      for (const b of (g.buckets || [])) {
        const pct = Math.max(0, Math.min(100, b.remaining_percent ?? Math.round((b.remaining_fraction || 0) * 100)));
        const cls = quotaLevelClass(pct);
        const cd = formatResetCountdown(b.reset_at);
        rows.push(`<div class="acct-quota-row">
          <div class="acct-quota-row-top">
            <span class="acct-quota-label">${esc(label)} · ${esc(b.window || b.name || "")}</span>
            <span class="acct-quota-pct ${cls}">${pct}%${cd ? ` <span class="acct-quota-reset">(${esc(cd)})</span>` : ""}</span>
          </div>
          <div class="acct-quota-bar"><div class="acct-quota-fill ${cls}" style="width:${pct}%"></div></div>
        </div>`);
      }
    }
    if (rows.length === 0) {
      return `<span class="acct-quota-muted">${esc(t("acct.noQuota"))}</span>`;
    }
    if (needsVerificationWarning(quota)) {
      rows.push(`<div class="acct-quota-warn">⚠ ${esc(t("acct.verifyWarning"))}</div>`);
    }
    const issue = quotaRefreshIssue(quota);
    if (issue) {
      const msg = issue.deferred ? issue.display : t("acct.cachedRefreshFailed", { err: issue.display });
      rows.push(`<div class="acct-quota-warn" title="${esc(issue.raw)}">⚠ ${esc(msg)}</div>`);
    }
    const updatedTip = quota.observed_at ? ` title="${esc(formatSavedAt(quota.observed_at))}"` : "";
    return `<div class="acct-quota-list"${updatedTip}>${rows.join("")}</div>`;
  }

  function formatMB(bytes) {
    if (!bytes) return "0 MB";
    return (bytes / (1024 * 1024)).toFixed(1) + " MB";
  }

  let xrayPollTimer = null;
  function renderXrayInstall(st) {
    const banner = document.getElementById("xray-download-banner");
    const titleEl = document.getElementById("xray-progress-title");
    const metaEl = document.getElementById("xray-progress-meta");
    const fillEl = document.getElementById("xray-progress-fill");
    const xrayBtn = document.getElementById("btn-install-xray");
    if (!banner || !st) return;

    const active = !!st.active;
    banner.classList.toggle("hidden", !active);
    if (xrayBtn) {
      xrayBtn.disabled = active;
    }
    if (!active) {
      if (xrayPollTimer) {
        clearInterval(xrayPollTimer);
        xrayPollTimer = null;
      }
      return;
    }

    const stageLabels = {
      downloading: "Downloading Xray-core...",
      verifying: "Verifying SHA-256 checksum...",
      extracting: "Extracting Xray binary...",
    };
    if (titleEl) {
      titleEl.textContent = stageLabels[st.stage] || "Installing Xray-core...";
    }
    if (metaEl) {
      if (st.stage === "downloading" && st.total_bytes > 0) {
        metaEl.textContent = `${formatMB(st.downloaded_bytes)} / ${formatMB(st.total_bytes)} (${st.percent || 0}%)`;
      } else if (st.stage === "downloading" && st.downloaded_bytes > 0) {
        metaEl.textContent = `${formatMB(st.downloaded_bytes)}`;
      } else if (st.stage === "verifying" || st.stage === "extracting") {
        metaEl.textContent = "100%";
      } else {
        metaEl.textContent = "...";
      }
    }
    if (fillEl) {
      const indeterminate = st.stage === "downloading" && !st.total_bytes;
      fillEl.classList.toggle("is-indeterminate", indeterminate);
      if (!indeterminate) {
        fillEl.style.width = `${st.percent || 0}%`;
      }
    }
  }

  function startXrayProgressPolling() {
    if (xrayPollTimer) return;
    renderXrayInstall({ active: true, stage: "downloading", downloaded_bytes: 0, total_bytes: 0, percent: 0 });
    xrayPollTimer = setInterval(async () => {
      try {
        const st = await api("/api/xray/status");
        renderXrayInstall(st);
      } catch {}
    }, 350);
  }

  async function triggerXrayAutoInstall() {
    const errBox = document.getElementById("gate-xray-error");
    if (errBox) errBox.classList.add("hidden");
    const gateBtn = document.getElementById("btn-gate-install-xray");
    if (gateBtn) gateBtn.disabled = true;
    startXrayProgressPolling();
    try {
      const r = await api("/api/xray/install", { method: "POST" });
      renderXrayInstall({ active: false });
      toast(t("diag.xrayInstalled", { path: r.path }));
      await refreshAll();
    } catch (e) {
      renderXrayInstall({ active: false });
      if (errBox) {
        errBox.textContent = t("vpn.xrayGate.downloadFailed", { err: e.message });
        errBox.classList.remove("hidden");
      }
      toast(e.message, true);
    } finally {
      if (gateBtn) gateBtn.disabled = false;
    }
  }

  document.getElementById("btn-install-xray")?.addEventListener("click", triggerXrayAutoInstall);
  document.getElementById("btn-gate-install-xray")?.addEventListener("click", triggerXrayAutoInstall);

  document.getElementById("btn-gate-recheck-xray")?.addEventListener("click", async () => {
    await refreshAll();
    if (window.__xrayInstalled) {
      toast(t("diag.xrayInstalled", { path: window.__xrayPath || "xray" }));
    } else {
      toast(t("vpn.xrayGate.requiredToast"), true);
    }
  });

  document.getElementById("btn-gate-upload-xray")?.addEventListener("click", () => {
    document.getElementById("input-gate-xray-file")?.click();
  });

  document.getElementById("input-gate-xray-file")?.addEventListener("change", async (ev) => {
    const file = ev.target.files?.[0];
    if (!file) return;
    const errBox = document.getElementById("gate-xray-error");
    if (errBox) errBox.classList.add("hidden");
    const uploadBtn = document.getElementById("btn-gate-upload-xray");
    if (uploadBtn) uploadBtn.disabled = true;
    try {
      const form = new FormData();
      form.append("file", file);
      const headers = { "X-Agy-Requested-With": "1" };
      if (apiToken) headers["X-Agy-Token"] = apiToken;
      const resp = await fetch("/api/xray/upload", {
        method: "POST",
        headers,
        credentials: "same-origin",
        body: form,
      });
      const data = await resp.json().catch(() => ({}));
      if (!resp.ok) throw new Error(data.error || `HTTP ${resp.status}`);
      toast(t("diag.xrayInstalled", { path: data.path }));
      await refreshAll();
    } catch (e) {
      if (errBox) {
        errBox.textContent = e.message;
        errBox.classList.remove("hidden");
      }
      toast(e.message, true);
    } finally {
      ev.target.value = "";
      if (uploadBtn) uploadBtn.disabled = false;
    }
  });

  document.getElementById("btn-copy-xray-dir")?.addEventListener("click", async () => {
    const dir = document.getElementById("gate-xray-bin-dir")?.textContent || "";
    if (!dir) return;
    await copyText(dir);
    toast(t("vpn.xrayGate.copiedDir", { path: dir }));
  });
  document.getElementById("btn-copy-xray-exe-dir")?.addEventListener("click", async () => {
    const dir = document.getElementById("gate-xray-exe-dir")?.textContent || "";
    if (!dir) return;
    await copyText(dir);
    toast(t("vpn.xrayGate.copiedDir", { path: dir }));
  });
  let latestUpdate = null;

  function renderUpdateResult(res, showRaw) {
    if (!res) return;
    latestUpdate = res;
    writeSessionJSON("agy_cache_update", res);
    const failed = res.status !== "ok" || !!res.error;
    const available = !failed && res.update_available;
    const outEl = document.getElementById("update-output");
    if (outEl && showRaw) {
      outEl.textContent = JSON.stringify(res, null, 2);
      outEl.classList.remove("hidden");
    }
    const applyBtn = document.getElementById("btn-apply-update");
    if (applyBtn) {
      applyBtn.classList.toggle("hidden", !available);
      applyBtn.textContent = res.staged ? t("diag.installUpdateReady") : t("diag.applyUpdate");
    }
    const latestVer = res.latest || res.latest_version || "new";
    const topUpdateBtn = document.getElementById("btn-topbar-update");
    const topUpdateText = document.getElementById("btn-topbar-update-text");
    if (topUpdateBtn) {
      topUpdateBtn.classList.toggle("hidden", !available);
      if (topUpdateText) {
        topUpdateText.textContent = t(res.staged ? "topbar.updateReady" : "topbar.updateAvailable", { ver: latestVer });
      }
    }
    const currentVer = res.current || res.current_version || document.getElementById("diag-core-version")?.textContent || "latest";
    const badgeEl = document.getElementById("update-badge");
    if (badgeEl) {
      badgeEl.textContent = failed ? t("diag.updateCheckFailed") : available
        ? (res.staged ? t("diag.updateReady", { ver: latestVer }) : t("diag.updateAvailable", { ver: latestVer }))
        : t("diag.upToDateVer", { ver: currentVer });
      badgeEl.classList.toggle("is-warn", failed || available);
    }
    const diagFooter = document.getElementById("diag-footer-status");
    if (diagFooter) {
      diagFooter.textContent = failed ? t("diag.updateCheckFailedFooter", { err: res.error || t("diag.updateCheckFailed") }) : available
        ? (res.staged ? t("diag.updateDownloadedFooter", { ver: latestVer }) : t("diag.updateAvailableFooter", { ver: latestVer }))
        : t("diag.noUpdatesFooter");
    }
  }

  let stagingInProgress = false;
  async function stageUpdateInBackground(res) {
    if (!res || !res.update_available || !res.asset_url || res.staged || stagingInProgress) {
      return;
    }
    stagingInProgress = true;
    const applyButtons = ["btn-topbar-update", "btn-apply-update"].map((id) => document.getElementById(id));
    for (const button of applyButtons) {
      if (button) button.disabled = true;
    }
    try {
      const { operation_id } = await api("/api/update/stage", { method: "POST", body: JSON.stringify(res) });
      for (let attempt = 0; operation_id && attempt < 120; attempt++) {
        await new Promise((resolve) => setTimeout(resolve, 500));
        const status = await api("/api/update/status");
        if (status.operation_id !== operation_id || status.state === "failed" || status.state === "cancelled") break;
        if (status.state === "completed") {
          if (latestUpdate === res && status.sha256_verified) {
            res.staged = true;
            renderUpdateResult(res, false);
          }
          break;
        }
      }
    } catch (_) {
      // Non-fatal: user can still click Apply Update to retry download & install.
    } finally {
      stagingInProgress = false;
      for (const button of applyButtons) {
        if (button) button.disabled = false;
      }
    }
  }

  let checkingForUpdates = false;
  async function checkForUpdates(showRaw = false) {
    if (checkingForUpdates || stagingInProgress) return;
    checkingForUpdates = true;
    let res;
    try {
      res = await api("/api/update/check", { method: "POST" });
      if (res?.status === "ok" && !res.error) {
        try { sessionStorage.setItem("agy_update_checked_at", String(Date.now())); } catch {}
      }
    } catch (e) {
      res = { status: "error", error: e.message };
      if (showRaw) toast(e.message, true);
    } finally {
      checkingForUpdates = false;
    }
    renderUpdateResult(res, showRaw);
    if (res?.status === "ok" && !res.error) stageUpdateInBackground(res);
  }

  document.getElementById("btn-check-update").addEventListener("click", () => checkForUpdates(true));
  const diagCopyBtn = document.getElementById("btn-diag-copy-exclusion");
  if (diagCopyBtn) {
    diagCopyBtn.addEventListener("click", async () => {
      if (!window.__xrayPath) {
        toast(t("diag.noXrayPath"), true);
        return;
      }
      await copyText(window.__xrayPath);
      toast(t("diag.copiedExclusion", { path: window.__xrayPath }));
      const diagFooter = document.getElementById("diag-footer-status");
      if (diagFooter) {
        diagFooter.textContent = t("diag.copiedExclusionFooter");
      }
    });
  }
  let applyingUpdate = false;
  async function applyUpdateAndRestart() {
    if (!latestUpdate?.update_available || stagingInProgress || applyingUpdate) return;
    applyingUpdate = true;
    const topBtn = document.getElementById("btn-topbar-update");
    const topText = document.getElementById("btn-topbar-update-text");
    const applyBtn = document.getElementById("btn-apply-update");
    if (topBtn) topBtn.disabled = true;
    if (applyBtn) applyBtn.disabled = true;
    if (topText) topText.textContent = t("topbar.restarting");
    try {
      const res = await api("/api/update/apply", { method: "POST", body: JSON.stringify(latestUpdate) });
      try {
        sessionStorage.removeItem("agy_cache_update");
        sessionStorage.removeItem("agy_update_checked_at");
      } catch {}
      if (res && res.restarting) {
        stopHealthMonitoring();
        if (topBtn) topBtn.classList.add("hidden");
        toast(t("diag.updateRestarting"));
        const startedAt = Date.now();
        const reloadPoll = setInterval(async () => {
          if (Date.now() - startedAt > 30000) {
            clearInterval(reloadPoll);
            return;
          }
          try {
            const st = await api("/api/status");
            if (st && st.version) {
              clearInterval(reloadPoll);
              window.location.reload();
            }
          } catch {}
        }, 700);
        return;
      }
      toast(res?.installed_path ? t("diag.updateAppliedPath", { path: res.installed_path }) : t("diag.updateApplied"));
    } catch (e) {
      toast(e.message, true);
      if (topBtn) topBtn.disabled = false;
      if (applyBtn) applyBtn.disabled = false;
      if (topText && latestUpdate) {
        topText.textContent = t(latestUpdate.staged ? "topbar.updateReady" : "topbar.updateAvailable", { ver: latestUpdate.latest || latestUpdate.latest_version || "new" });
      }
    } finally {
      applyingUpdate = false;
    }
  }
  document.getElementById("btn-apply-update").addEventListener("click", applyUpdateAndRestart);
  const topbarUpdateBtn = document.getElementById("btn-topbar-update");
  if (topbarUpdateBtn) {
    topbarUpdateBtn.addEventListener("click", applyUpdateAndRestart);
  }

  async function refreshLogs() {
    try {
      const filterEl = document.getElementById("logs-filter");
      const category = filterEl ? filterEl.value : "all";
      const res = await api(`/api/logs?category=${encodeURIComponent(category)}`);
      document.getElementById("logs-path").textContent = res.path ? `(${res.path})` : "";
      document.getElementById("logs-output").textContent = (res.lines && res.lines.length) ? res.lines.join("\n") : t("diag.noLogs");
    } catch (e) {
      document.getElementById("logs-output").textContent = t("diag.logsLoadError", { err: e.message });
    }
  }
  const logsFilterEl = document.getElementById("logs-filter");
  if (logsFilterEl) {
    logsFilterEl.addEventListener("change", refreshLogs);
  }
  document.getElementById("btn-refresh-logs").addEventListener("click", async () => {
    await refreshLogs();
    toast(t("diag.logsRefreshed"));
  });
  function downloadTextFile(filename, text, mime) {
    const blob = new Blob([text], { type: mime || "text/plain;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  document.getElementById("btn-save-logs")?.addEventListener("click", async () => {
    try {
      const res = await api("/api/logs?category=all");
      const lines = (res.lines && res.lines.length) ? res.lines.join("\n") : "";
      if (!lines) { toast(t("diag.noLogs"), true); return; }
      const stamp = new Date().toISOString().replace(/[:.]/g, "-");
      downloadTextFile(`agyconnect-logs-${stamp}.log`, lines + "\n", "text/plain;charset=utf-8");
      toast(t("diag.logsSaved"));
    } catch (e) { toast(e.message, true); }
  });
  document.getElementById("btn-save-traffic")?.addEventListener("click", async () => {
    try {
      const res = await api("/api/traffic?limit=1000");
      const entries = res.entries || [];
      if (!entries.length) { toast(t("diag.trafficEmpty"), true); return; }
      const stamp = new Date().toISOString().replace(/[:.]/g, "-");
      const jsonl = entries.map((e) => JSON.stringify(e)).join("\n") + "\n";
      downloadTextFile(`antigravity-traffic-${stamp}.jsonl`, jsonl, "application/x-ndjson;charset=utf-8");
      toast(t("diag.logsSaved"));
    } catch (e) { toast(e.message, true); }
  });
  document.getElementById("btn-clear-logs").addEventListener("click", async () => {
    try {
      await api("/api/logs", { method: "DELETE" });
      document.getElementById("logs-output").textContent = t("diag.noLogs");
      toast(t("diag.logsCleared"));
    } catch (e) { toast(e.message, true); }
  });

  function renderTrafficEntryHTML(e) {
    const target = e.path ? `${e.host}${e.path}` : (e.port ? `${e.host}:${e.port}` : (e.host || ""));
    const st = Number(e.status || 0);
    const stClass = st >= 200 && st < 300 ? "is-ok" : (st >= 400 ? "is-err" : "is-warn");
    const tsShort = (e.ts || "").replace(/^.*T/, "").replace(/\.\d+Z$/, "Z");
    const hasBody = !!(e.req_body || e.resp_body || e.error);
    const capSnippet = (s) => (s && s.length > 4000) ? (s.slice(0, 4000) + "\n... (truncated)") : (s || "");
    const bodyHtml = hasBody ? `<div class="traffic-body">
      ${e.req_body ? `<pre class="traffic-pre">REQ: ${esc(capSnippet(e.req_body))}</pre>` : ""}
      ${e.resp_body ? `<pre class="traffic-pre">RESP: ${esc(capSnippet(e.resp_body))}</pre>` : ""}
      ${e.error ? `<pre class="traffic-pre">ERR: ${esc(e.error)}</pre>` : ""}
    </div>` : "";
    return `<details class="traffic-item">
      <summary class="traffic-summary">
        <span class="traffic-badge ${stClass}">${st || "-"}</span>
        <span class="traffic-badge">${esc(e.kind || "")}</span>
        <span>${esc(e.method || "")}</span>
        <span class="traffic-target" title="${esc(target)}">${esc(target)}</span>
        <span class="traffic-meta">${esc(String(e.latency_ms ?? 0))}ms · ${esc(tsShort)}</span>
      </summary>
      ${bodyHtml}
    </details>`;
  }

  let trafficReqSeq = 0;
  let trafficFilterTimer = null;
  async function refreshTraffic(force) {
    const outEl = document.getElementById("traffic-output");
    if (!outEl) return;
    if (!force && outEl.querySelector("details[open]")) return;
    const seq = ++trafficReqSeq;
    try {
      const filterEl = document.getElementById("traffic-filter");
      const q = filterEl ? filterEl.value.trim() : "";
      const res = await api(`/api/traffic?limit=150&filter=${encodeURIComponent(q)}`);
      if (seq !== trafficReqSeq) return;
      const pathEl = document.getElementById("traffic-path");
      if (pathEl) pathEl.textContent = res.file ? `(${res.file})` : "";
      const toggleBtn = document.getElementById("btn-traffic-toggle");
      if (toggleBtn) {
        const key = res.paused ? "diag.trafficResume" : "diag.trafficPause";
        toggleBtn.dataset.i18n = key;
        toggleBtn.textContent = t(key);
        toggleBtn.dataset.paused = res.paused ? "1" : "0";
      }
      const entries = (res.entries || []).slice().reverse();
      outEl.innerHTML = entries.length
        ? entries.map(renderTrafficEntryHTML).join("")
        : `<div class="diag-codebox">${esc(t("diag.trafficEmpty"))}</div>`;
    } catch (e) {
      if (seq !== trafficReqSeq) return;
      outEl.innerHTML = `<div class="diag-codebox">${esc(e.message)}</div>`;
    }
  }
  document.getElementById("traffic-filter")?.addEventListener("input", () => {
    if (trafficFilterTimer) clearTimeout(trafficFilterTimer);
    trafficFilterTimer = setTimeout(() => {
      trafficFilterTimer = null;
      refreshTraffic(true);
    }, 180);
  });
  document.getElementById("btn-refresh-traffic")?.addEventListener("click", () => refreshTraffic(true));
  document.getElementById("btn-traffic-toggle")?.addEventListener("click", async (ev) => {
    const btn = ev.currentTarget;
    const currentlyPaused = btn.dataset.paused === "1";
    try {
      await api("/api/traffic/toggle", { method: "POST", body: JSON.stringify({ paused: !currentlyPaused }) });
      await refreshTraffic(true);
    } catch (e) { toast(e.message, true); }
  });
  document.getElementById("btn-clear-traffic")?.addEventListener("click", async () => {
    ++trafficReqSeq;
    try {
      await api("/api/traffic", { method: "DELETE" });
      const outEl = document.getElementById("traffic-output");
      if (outEl) outEl.innerHTML = `<div class="diag-codebox">${esc(t("diag.trafficEmpty"))}</div>`;
      toast(t("diag.trafficCleared"));
    } catch (e) { toast(e.message, true); }
  });

  let starPromptChecked = false;
  let starPromptEligible = false;
  let starAlreadyConfirming = false;
  let starGithubUrl = "https://github.com/javadSharifi/AgyConnect";

  function maybeTriggerStarPrompt() {
    if (starPromptChecked || !starPromptEligible) return;
    const anyOpenModal = document.querySelector(".modal:not(.hidden)");
    if (anyOpenModal) return;
    starPromptChecked = true;
    openStarModal();
  }

  function openStarModal() {
    const modal = document.getElementById("star-support-modal");
    if (!modal) return;
    starAlreadyConfirming = false;
    const reaction = document.getElementById("star-reaction");
    if (reaction) {
      reaction.textContent = "";
      reaction.classList.add("hidden");
    }
    const alreadyBtn = document.getElementById("btn-star-already");
    if (alreadyBtn) {
      alreadyBtn.textContent = t("star.already");
    }
    modal.classList.remove("hidden");
  }

  async function completeStarPrompt(action) {
    starPromptEligible = false;
    const modal = document.getElementById("star-support-modal");
    if (modal) modal.classList.add("hidden");
    try {
      await api("/api/star-prompt/complete", {
        method: "POST",
        body: JSON.stringify({ action }),
      });
    } catch (_) {}
    maybePromptNotifications();
  }

  document.getElementById("btn-star-close")?.addEventListener("click", () => completeStarPrompt("later"));
  document.getElementById("btn-star-later")?.addEventListener("click", () => completeStarPrompt("later"));
  document.getElementById("btn-star-already")?.addEventListener("click", async () => {
    if (!starAlreadyConfirming) {
      starAlreadyConfirming = true;
      const reaction = document.getElementById("star-reaction");
      if (reaction) {
        reaction.textContent = t("star.alreadyReaction");
        reaction.classList.remove("hidden");
      }
      const btn = document.getElementById("btn-star-already");
      if (btn) btn.textContent = t("star.alreadyConfirm");
      return;
    }
    await completeStarPrompt("already_starred");
    toast(t("star.alreadyToast"));
  });
  document.getElementById("btn-star-go")?.addEventListener("click", async () => {
    window.open(starGithubUrl, "_blank", "noopener,noreferrer");
    await completeStarPrompt("starred");
    toast(t("star.goToast"));
  });

  // VPN Connection Wizard
  let wizardTimer = null;
  const wizardModal = document.getElementById("vpn-wizard-modal");
  const wizardChoiceStep = document.getElementById("wizard-step-choice");
  const wizardProgressStep = document.getElementById("wizard-step-progress");
  const wizardChoiceGrid = wizardModal?.querySelector(".wizard-choice-grid");
  const wizardCustomPanel = document.getElementById("wizard-custom-panel");
  const wizardUseConfigsFile = document.getElementById("wizard-use-configs-file");
  const wizardCustomInput = document.getElementById("wizard-custom-input");

  function resetWizardUI() {
    if (wizardTimer) {
      clearInterval(wizardTimer);
      wizardTimer = null;
    }
    wizardChoiceStep?.classList.remove("hidden");
    wizardProgressStep?.classList.add("hidden");
    wizardChoiceGrid?.classList.remove("hidden");
    wizardCustomPanel?.classList.add("hidden");
    document.getElementById("wizard-result-box")?.classList.add("hidden");
    document.getElementById("wizard-error-box")?.classList.add("hidden");
    document.getElementById("btn-wizard-stop")?.classList.remove("hidden");
    document.getElementById("btn-wizard-retry")?.classList.add("hidden");
    document.getElementById("btn-wizard-done")?.classList.add("hidden");
  }

  function setWizardStageState(el, state, metaText) {
    if (!el) return;
    el.classList.remove("is-active", "is-done", "is-err");
    if (state) el.classList.add(state);
    const meta = el.querySelector(".wizard-stage-meta");
    if (meta && metaText !== undefined) meta.textContent = metaText;
  }

  function updateWizardProgress(st) {
    const stageScan = document.getElementById("wizard-stage-scan");
    const stageBench = document.getElementById("wizard-stage-bench");
    const stageConnect = document.getElementById("wizard-stage-connect");
    const bar = document.getElementById("wizard-progress-bar");
    const statusText = document.getElementById("wizard-status-text");

    const phase = st.phase || "scanning";
    const okCount = st.ok_count || 0;
    const targetOK = st.target_ok || 10;
    const done = st.done || 0;
    const total = st.total || 0;

    if (phase === "scanning") {
      setWizardStageState(stageScan, "is-active", t("wizard.okMeta", { ok: okCount, target: targetOK }));
      setWizardStageState(stageBench, "", t("wizard.pending"));
      setWizardStageState(stageConnect, "", t("wizard.pending"));
      const pct = Math.min(60, Math.round((okCount / targetOK) * 60));
      if (bar) bar.style.width = `${pct}%`;
      if (statusText) statusText.textContent = total
        ? t("wizard.scanningProgress", { done, total, ok: okCount, target: targetOK })
        : t("wizard.scanningFetch");
    } else if (phase === "benchmarking") {
      setWizardStageState(stageScan, "is-done", t("wizard.okCount", { ok: okCount }));
      setWizardStageState(stageBench, "is-active", t("wizard.testingTop3"));
      setWizardStageState(stageConnect, "", t("wizard.pending"));
      if (bar) bar.style.width = "80%";
      if (statusText) statusText.textContent = t("wizard.benchDesc");
    } else if (phase === "connecting") {
      setWizardStageState(stageScan, "is-done", t("wizard.okCount", { ok: okCount }));
      setWizardStageState(stageBench, "is-done", t("wizard.ranked"));
      setWizardStageState(stageConnect, "is-active", t("wizard.connecting"));
      if (bar) bar.style.width = "92%";
      if (statusText) statusText.textContent = t("wizard.connectDesc");
    } else if (st.state === "done") {
      setWizardStageState(stageScan, "is-done", t("wizard.okCount", { ok: okCount }));
      setWizardStageState(stageBench, "is-done", t("wizard.done"));
      setWizardStageState(stageConnect, "is-done", t("wizard.connected"));
      if (bar) bar.style.width = "100%";
      if (statusText) statusText.textContent = t("wizard.completed");
    }
  }

  async function startWizardScan(payload) {
    wizardChoiceStep?.classList.add("hidden");
    wizardProgressStep?.classList.remove("hidden");
    document.getElementById("wizard-result-box")?.classList.add("hidden");
    document.getElementById("wizard-error-box")?.classList.add("hidden");
    document.getElementById("btn-wizard-stop")?.classList.remove("hidden");
    document.getElementById("btn-wizard-retry")?.classList.add("hidden");
    document.getElementById("btn-wizard-done")?.classList.add("hidden");
    updateWizardProgress({ phase: "scanning", ok_count: 0, target_ok: 10, done: 0, total: 0 });

    try {
      await api("/api/vpn/scan", {
        method: "POST",
        body: JSON.stringify({
          ...payload,
          connect: true,
          wizard: true,
          max_ok: 10,
          benchmark_top_n: 3,
        }),
      });
      if (wizardTimer) clearInterval(wizardTimer);
      wizardTimer = setInterval(async () => {
        try {
          const st = await api("/api/vpn/scan/status");
          updateWizardProgress(st);
          if (st.state !== "running") {
            clearInterval(wizardTimer);
            wizardTimer = null;
            document.getElementById("btn-wizard-stop")?.classList.add("hidden");
            if (st.state === "done") {
              document.getElementById("btn-wizard-done")?.classList.remove("hidden");
              const resBox = document.getElementById("wizard-result-box");
              const node = st.selected_node;
              if (resBox) {
                const speedStr = node && node.speed_kbps ? `${Math.round(node.speed_kbps)} Kbps` : "N/A";
                const pingStr = node && node.latency_ms ? `${node.latency_ms} ms` : "N/A";
                resBox.innerHTML = node
                  ? t("wizard.resultConnected", { name: esc(node.name || node.protocol || "Best Node"), ping: esc(pingStr), speed: esc(speedStr) })
                  : t("wizard.resultFallback");
                resBox.classList.remove("hidden");
              }
              await refreshAll();
              runEndpointProbe();
            } else {
              document.getElementById("btn-wizard-retry")?.classList.remove("hidden");
              document.getElementById("btn-wizard-done")?.classList.remove("hidden");
              const errBox = document.getElementById("wizard-error-box");
              if (errBox) {
                errBox.textContent = st.error || (st.state === "stopped" ? t("wizard.stoppedByUser") : t("wizard.failed"));
                errBox.classList.remove("hidden");
              }
            }
          }
        } catch (pollErr) {
          clearInterval(wizardTimer);
          wizardTimer = null;
          toast(pollErr.message, true);
        }
      }, 800);
    } catch (e) {
      document.getElementById("btn-wizard-stop")?.classList.add("hidden");
      document.getElementById("btn-wizard-retry")?.classList.remove("hidden");
      document.getElementById("btn-wizard-done")?.classList.remove("hidden");
      const errBox = document.getElementById("wizard-error-box");
      if (errBox) {
        errBox.textContent = e.message;
        errBox.classList.remove("hidden");
      }
    }
  }

  document.getElementById("btn-start-wizard")?.addEventListener("click", () => {
    if (!window.__xrayInstalled) {
      toast(t("vpn.xrayGate.requiredToast"), true);
      activateTab("vpn");
      return;
    }
    resetWizardUI();
    wizardModal?.classList.remove("hidden");
  });
  document.getElementById("btn-wizard-close")?.addEventListener("click", () => {
    if (wizardTimer) {
      clearInterval(wizardTimer);
      wizardTimer = null;
      api("/api/vpn/scan/stop", { method: "POST" }).catch(() => {});
    }
    wizardModal?.classList.add("hidden");
  });
  document.getElementById("btn-wizard-done")?.addEventListener("click", () => {
    wizardModal?.classList.add("hidden");
  });
  document.getElementById("btn-wizard-retry")?.addEventListener("click", () => {
    resetWizardUI();
  });
  document.getElementById("btn-wizard-free")?.addEventListener("click", () => {
    startWizardScan({ mode: "free", source: "top100", input: "", anti_dpi: true });
  });
  document.getElementById("btn-wizard-custom")?.addEventListener("click", () => {
    wizardChoiceGrid?.classList.add("hidden");
    wizardCustomPanel?.classList.remove("hidden");
  });
  document.getElementById("btn-wizard-back")?.addEventListener("click", () => {
    wizardCustomPanel?.classList.add("hidden");
    wizardChoiceGrid?.classList.remove("hidden");
  });
  wizardUseConfigsFile?.addEventListener("change", () => {
    if (wizardCustomInput) {
      wizardCustomInput.classList.toggle("hidden", wizardUseConfigsFile.checked);
    }
  });
  document.getElementById("btn-wizard-run-custom")?.addEventListener("click", () => {
    const useFile = Boolean(wizardUseConfigsFile?.checked);
    const input = (wizardCustomInput?.value || "").trim();
    if (!useFile && !input) {
      toast(t("wizard.pasteRequired"), true);
      return;
    }
    const antiDpi = Boolean(document.getElementById("wizard-antidpi")?.checked);
    startWizardScan({
      mode: useFile ? "configs_file" : "paste",
      source: "",
      input,
      anti_dpi: antiDpi,
    });
  });
  document.getElementById("btn-wizard-stop")?.addEventListener("click", async () => {
    try {
      await api("/api/vpn/scan/stop", { method: "POST" });
    } catch (e) {
      toast(e.message, true);
    }
  });

  // One-Click Gemini / Antigravity Unlock
  let unlockTimer = null;
  const unlockModal = document.getElementById("unlock-modal");
  const unlockSetup = document.getElementById("unlock-setup");
  const unlockProgress = document.getElementById("unlock-progress");
  const UNLOCK_STAGE_KEYS = ["proxy", "vpn", "verify", "system_proxy", "clean", "open", "antigravity"];

  function stopUnlockPoll() {
    if (unlockTimer) {
      clearInterval(unlockTimer);
      unlockTimer = null;
    }
  }

  function setUnlockStage(key, cls, meta) {
    const el = document.querySelector(`[data-unlock-stage="${key}"]`);
    if (!el) return;
    el.classList.remove("is-active", "is-done", "is-err");
    if (cls) el.classList.add(cls);
    const m = el.querySelector(".wizard-stage-meta");
    if (m && meta !== undefined) m.textContent = meta;
  }

  function resetUnlockUI() {
    stopUnlockPoll();
    UNLOCK_STAGE_KEYS.forEach((k) => setUnlockStage(k, "", t("wizard.pending")));
    const bar = document.getElementById("unlock-progress-bar");
    if (bar) bar.style.width = "0%";
    const statusText = document.getElementById("unlock-status-text");
    if (statusText) statusText.textContent = t("unlock.idle");
    document.getElementById("unlock-error-box")?.classList.add("hidden");
    document.getElementById("btn-unlock-retry")?.classList.add("hidden");
  }

  async function loadUnlockConfig() {
    try {
      const cfg = await api("/api/unlock/config");
      const sub = document.getElementById("unlock-sub-input");
      if (sub && cfg.subscription_url) sub.value = cfg.subscription_url;
      const map = {
        "unlock-opt-refresh": cfg.refresh_nodes,
        "unlock-opt-clean": cfg.clean_cookies,
        "unlock-opt-sysproxy": cfg.system_proxy,
        "unlock-opt-launch": cfg.launch_antigravity,
      };
      Object.entries(map).forEach(([id, val]) => {
        const el = document.getElementById(id);
        if (el && val !== undefined) el.checked = !!val;
      });
    } catch (e) {
      // Keep the checked defaults baked into the HTML.
    }
  }

  async function openUnlockModal() {
    unlockModal?.classList.remove("hidden");
    unlockSetup?.classList.remove("hidden");
    unlockProgress?.classList.add("hidden");
    resetUnlockUI();
    loadUnlockConfig();
    try {
      const st = await api("/api/unlock/status");
      if (st.state === "running") {
        unlockSetup?.classList.add("hidden");
        unlockProgress?.classList.remove("hidden");
        renderUnlockStatus(st);
        startUnlockPoll();
      }
    } catch (e) {
      // Status is optional — the modal still opens with defaults.
    }
  }

  function closeUnlockModal() {
    stopUnlockPoll();
    unlockModal?.classList.add("hidden");
  }

  document.getElementById("btn-unlock-gemini")?.addEventListener("click", openUnlockModal);
  document.getElementById("btn-unlock-close")?.addEventListener("click", closeUnlockModal);
  document.getElementById("btn-unlock-close2")?.addEventListener("click", closeUnlockModal);
  document.getElementById("btn-unlock-retry")?.addEventListener("click", () => {
    unlockProgress?.classList.add("hidden");
    unlockSetup?.classList.remove("hidden");
    resetUnlockUI();
  });
  unlockModal?.addEventListener("click", (e) => {
    if (e.target === unlockModal) closeUnlockModal();
  });

  function renderUnlockStatus(st) {
    const steps = st.steps || [];
    let doneCount = 0;
    steps.forEach((step) => {
      let cls = "";
      if (step.status === "ok" || step.status === "skipped") cls = "is-done";
      else if (step.status === "running") cls = "is-active";
      else if (step.status === "error") cls = "is-err";
      const meta = step.detail || (step.status === "pending" ? t("wizard.pending") : "");
      setUnlockStage(step.key, cls, meta);
      if (step.status === "ok" || step.status === "skipped") doneCount += 1;
    });
    const total = Math.max(1, steps.length || UNLOCK_STAGE_KEYS.length);
    const bar = document.getElementById("unlock-progress-bar");
    if (bar) bar.style.width = `${Math.round((doneCount / total) * 100)}%`;
    const statusText = document.getElementById("unlock-status-text");
    if (statusText) {
      if (st.state === "running") statusText.textContent = t("unlock.running");
      else if (st.state === "done") {
        const hasWarn = Array.isArray(st.steps) && st.steps.some((s) => s.status === "error");
        statusText.textContent = t(hasWarn ? "unlock.doneWarn" : "unlock.done");
      } else if (st.state === "error") statusText.textContent = t("unlock.failed");
    }
    const errBox = document.getElementById("unlock-error-box");
    if (errBox) {
      if (st.state === "error" && st.error) {
        errBox.textContent = st.error;
        errBox.classList.remove("hidden");
      } else {
        errBox.classList.add("hidden");
      }
    }
    if (st.state === "done" || st.state === "error") {
      document.getElementById("btn-unlock-retry")?.classList.remove("hidden");
    }
  }

  function startUnlockPoll() {
    stopUnlockPoll();
    unlockTimer = setInterval(async () => {
      try {
        const st = await api("/api/unlock/status");
        renderUnlockStatus(st);
        if (st.state !== "running") {
          stopUnlockPoll();
          if (st.state === "done") {
            await refreshAll();
            runEndpointProbe();
          }
        }
      } catch (e) {
        stopUnlockPoll();
        toast(e.message, true);
      }
    }, 900);
  }

  document.getElementById("btn-unlock-run")?.addEventListener("click", async () => {
    const btn = document.getElementById("btn-unlock-run");
    if (btn?.disabled) return;
    const sub = (document.getElementById("unlock-sub-input")?.value || "").trim();
    if (sub && !/^https?:\/\/\S+$/.test(sub)) {
      toast(t("unlock.badSub"), true);
      return;
    }
    const cfg = {
      subscription_url: sub,
      refresh_nodes: !!document.getElementById("unlock-opt-refresh")?.checked,
      clean_cookies: !!document.getElementById("unlock-opt-clean")?.checked,
      system_proxy: !!document.getElementById("unlock-opt-sysproxy")?.checked,
      launch_antigravity: !!document.getElementById("unlock-opt-launch")?.checked,
    };
    if (btn) btn.disabled = true;
    try {
      await api("/api/unlock/run", { method: "POST", body: JSON.stringify(cfg) });
      unlockSetup?.classList.add("hidden");
      unlockProgress?.classList.remove("hidden");
      resetUnlockUI();
      startUnlockPoll();
    } catch (e) {
      toast(e.message, true);
    } finally {
      if (btn) btn.disabled = false;
    }
  });

  // Instant Disconnect & Dirty IP Alerts
  const NOTIF_PROMPT_KEY = "agy_notif_prompt_seen";
  const monitorState = {
    online: typeof navigator !== "undefined" ? navigator.onLine : true,
    apiReachable: null,
    proxyHealthy: null,
    vpnRunning: null,
    ipStatus: null,
    ipAlerted: false,
    userInitiatedShutdown: false,
    userInitiatedProxyStop: false,
    userInitiatedVpnDisconnect: false,
    statusPolling: false,
    ipPolling: false,
  };

  function notifSupported() {
    return typeof window !== "undefined" && "Notification" in window;
  }

  function updateNotifButton() {
    const btn = document.getElementById("btn-notif-toggle");
    if (!btn) return;
    if (!notifSupported()) {
      btn.classList.add("hidden");
      return;
    }
    const perm = Notification.permission;
    btn.classList.toggle("is-notif-on", perm === "granted");
    btn.classList.toggle("is-notif-off", perm === "denied");
    if (perm === "granted") {
      btn.title = t("notif.btnEnabled");
    } else if (perm === "denied") {
      btn.title = t("notif.btnBlocked");
    } else {
      btn.title = t("notif.btnDefault");
    }
  }

  function sendAlertNotification(tag, title, body) {
    toast(`${title}: ${body}`, true);
    if (!notifSupported() || Notification.permission !== "granted") return;
    try {
      const n = new Notification(title, { body, tag, renotify: true });
      n.onclick = () => {
        try { window.focus(); } catch (_) {}
        n.close();
      };
    } catch (_) {}
  }

  function openNotifModal() {
    const modal = document.getElementById("notif-prompt-modal");
    if (modal) modal.classList.remove("hidden");
  }

  function closeNotifModal(markSeen = true) {
    const modal = document.getElementById("notif-prompt-modal");
    if (modal) modal.classList.add("hidden");
    if (markSeen) {
      try { localStorage.setItem(NOTIF_PROMPT_KEY, "1"); } catch (_) {}
    }
  }

  function maybePromptNotifications() {
    if (!notifSupported()) return;
    if (Notification.permission !== "default") return;
    try {
      if (localStorage.getItem(NOTIF_PROMPT_KEY)) return;
    } catch (_) {}
    const starModal = document.getElementById("star-support-modal");
    if (starModal && !starModal.classList.contains("hidden")) return;
    openNotifModal();
  }

  async function requestNotifPermission() {
    if (!notifSupported()) {
      closeNotifModal(true);
      return;
    }
    try {
      const perm = await Notification.requestPermission();
      closeNotifModal(true);
      updateNotifButton();
      if (perm === "granted") {
        toast(t("notif.enabledToast"));
        try {
          new Notification(t("notif.enabledTitle"), {
            body: t("notif.enabledBody"),
            tag: "agy-notif-enabled",
          });
        } catch (_) {}
      } else if (perm === "denied") {
        toast(t("notif.deniedToast"), true);
      }
    } catch (e) {
      closeNotifModal(true);
      toast(t("notif.errorToast", { err: e.message }), true);
    }
  }

  document.getElementById("btn-notif-close")?.addEventListener("click", () => closeNotifModal(true));
  document.getElementById("btn-notif-later")?.addEventListener("click", () => closeNotifModal(true));
  document.getElementById("btn-notif-allow")?.addEventListener("click", requestNotifPermission);
  document.getElementById("btn-notif-toggle")?.addEventListener("click", () => {
    if (!notifSupported()) return;
    const perm = Notification.permission;
    if (perm === "granted") {
      toast(t("notif.activeToast"));
      try {
        new Notification(t("notif.activeTitle"), {
          body: t("notif.activeBody"),
          tag: "agy-notif-test",
          renotify: true,
        });
      } catch (_) {}
    } else if (perm === "denied") {
      toast(t("notif.blockedToast"), true);
    } else {
      requestNotifPermission();
    }
  });

  function updateAlertBanner() {
    const banner = document.getElementById("dash-alert-banner");
    const titleEl = document.getElementById("dash-alert-title");
    const descEl = document.getElementById("dash-alert-desc");
    const actionsEl = document.getElementById("dash-alert-actions");
    if (!banner || !titleEl || !descEl || !actionsEl) return;

    const st = window.__lastStatus || {};
    const pool = window.__lastPool || {};
    const ipRes = window.__lastIPReport || null;
    const rt = st.vpn_runtime || {};
    const vpnState = st.vpn_state || {};
    const servers = pool.servers || vpnState.servers || [];
    const vpnRunning = !!rt.running;
    const vpnEnabled = !!vpnState.enabled;

    let kind = "";
    let title = "";
    let desc = "";
    const actions = [];

    const unlockerDiag = (st.diagnostics || []).find((d) => d.name === "unlockers" && !d.ok);

    if (st.proxy_healthy === false) {
      kind = "is-error";
      title = t("dash.alert.proxyStoppedTitle");
      desc = t("dash.alert.proxyStoppedDesc");
      actions.push({ label: t("dash.proxy.enable"), cls: "dash-btn-primary", onClick: () => document.getElementById("btn-proxy-enable")?.click() });
    } else if (unlockerDiag) {
      kind = "is-error";
      title = t("dash.alert.unlockersTitle");
      desc = t("dash.alert.unlockersDesc", { detail: unlockerDiag.summary || "agunlocker" });
      actions.push({
        label: t("dash.alert.cleanUnlockers"),
        cls: "dash-btn-primary",
        onClick: async () => {
          try {
            await api("/api/diagnostics/resolve-unlockers", { method: "POST" });
            toast(t("diag.unlockersCleaned"));
            await refreshAll();
          } catch (e) { toast(e.message, true); }
        },
      });
    } else if (ipRes && (ipRes.status === "blocked" || ipRes.geo?.is_restricted)) {
      kind = "is-error";
      const ipInfo = ipRes.geo?.ip ? `${ipRes.geo.ip} (${ipRes.geo.country_code || "-"})` : t("dash.alert.currentIp");
      title = t("dash.alert.dirtyIpTitle");
      desc = t("dash.alert.dirtyIpDesc", { ip: ipInfo });
      if (servers.length > 1) {
        const nextIdx = ((rt.active_index ?? 0) + 1) % servers.length;
        actions.push({
          label: t("dash.alert.switchNext"),
          cls: "dash-btn-primary",
          onClick: async () => {
            try {
              await api("/api/vpn/switch", { method: "POST", body: JSON.stringify({ index: nextIdx }) });
              toast(t("vpn.pool.switchedNext"));
              window.__lastExitOrg = "";
              await refreshAll();
              runEndpointProbe();
            } catch (e) { toast(e.message, true); }
          },
        });
      }
      actions.push({ label: t("dash.vpn.wizard"), cls: "dash-btn-secondary", onClick: () => document.getElementById("btn-start-wizard")?.click() });
    } else if (rt.last_error && !vpnRunning) {
      kind = "is-error";
      title = t("dash.alert.vpnErrTitle");
      desc = rt.last_error;
      if (servers.length > 0) {
        actions.push({ label: t("dash.alert.reconnect"), cls: "dash-btn-primary", onClick: () => document.getElementById("btn-dash-vpn-connect")?.click() });
      }
      actions.push({ label: t("dash.vpn.wizard"), cls: "dash-btn-secondary", onClick: () => document.getElementById("btn-start-wizard")?.click() });
    } else if (!vpnRunning && !vpnEnabled && ipRes && (ipRes.status === "error" || ipRes.error)) {
      kind = "is-error";
      title = t("dash.alert.notConnectedTitle");
      desc = t("dash.alert.notConnectedDesc");
      if (servers.length > 0) {
        actions.push({ label: t("dash.vpn.connectTop"), cls: "dash-btn-primary", onClick: () => document.getElementById("btn-dash-vpn-connect")?.click() });
      }
      actions.push({ label: t("dash.vpn.wizard"), cls: servers.length > 0 ? "dash-btn-secondary" : "dash-btn-primary", onClick: () => document.getElementById("btn-start-wizard")?.click() });
    } else if (!vpnRunning && !vpnEnabled && servers.length === 0 && ipRes && !isDirectIPClean()) {
      kind = "is-warn";
      title = t("dash.alert.noNodesTitle");
      desc = t("dash.alert.noNodesDesc");
      actions.push({ label: t("dash.vpn.wizardSetup"), cls: "dash-btn-primary", onClick: () => document.getElementById("btn-start-wizard")?.click() });
    }

    if (!title) {
      banner.classList.add("hidden");
      return;
    }

    banner.className = `dash-alert-banner ${kind}`;
    titleEl.textContent = title;
    descEl.textContent = desc;
    actionsEl.innerHTML = "";
    actions.forEach((a) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `dash-btn-sm ${a.cls}`;
      btn.textContent = a.label;
      btn.addEventListener("click", a.onClick);
      actionsEl.appendChild(btn);
    });
  }

  function evaluateStatusAlerts(st) {
    if (!st) return;
    monitorState.apiReachable = true;

    const proxyHealthy = !!st.proxy_healthy;
    if (monitorState.proxyHealthy === true && !proxyHealthy) {
      if (!monitorState.userInitiatedProxyStop && !monitorState.userInitiatedShutdown) {
        sendAlertNotification(
          "agy-proxy-down",
          t("notif.proxyDownTitle"),
          t("notif.proxyDownBody")
        );
      }
      monitorState.userInitiatedProxyStop = false;
    } else if (proxyHealthy) {
      monitorState.userInitiatedProxyStop = false;
    }
    monitorState.proxyHealthy = proxyHealthy;

    const rt = st.vpn_runtime || {};
    const vpnRunning = !!rt.running;
    if (monitorState.vpnRunning === true && !vpnRunning) {
      if (!monitorState.userInitiatedVpnDisconnect && !monitorState.userInitiatedShutdown) {
        const reason = rt.last_error ? `: ${rt.last_error}` : ".";
        sendAlertNotification(
          "agy-vpn-down",
          t("notif.vpnDownTitle"),
          t("notif.vpnDownBody", { reason })
        );
      }
      monitorState.userInitiatedVpnDisconnect = false;
    } else if (vpnRunning) {
      monitorState.userInitiatedVpnDisconnect = false;
    }
    monitorState.vpnRunning = vpnRunning;
  }

  function evaluateIPAlerts(res) {
    if (!res || res.error) {
      if (monitorState.online && monitorState.ipStatus === "ok" && !monitorState.ipAlerted) {
        monitorState.ipAlerted = true;
        const rawErr = (res && res.error) ? String(res.error).trim() : "";
        const body = /^unauthorized$/i.test(rawErr)
          ? t("auth.sessionExpired")
          : (rawErr ? t("notif.connLostBodyErr", { err: rawErr }) : t("notif.connLostBodyGeneric"));
        sendAlertNotification(
          "agy-ip-error",
          t("notif.connLostTitle"),
          body
        );
      }
      monitorState.ipStatus = "error";
      return;
    }

    const st = res.status || "error";
    if (st === "ok") {
      setTimeout(maybeTriggerStarPrompt, 600);
    }
    const geo = res.geo || {};
    const isDirty = st === "blocked" || !!geo.is_restricted;

    if (isDirty) {
      if (!monitorState.ipAlerted || monitorState.ipStatus !== "blocked") {
        monitorState.ipAlerted = true;
        const ipPart = geo.ip ? `${geo.ip} (${geo.country_code || "-"})` : t("dash.alert.currentIp");
        sendAlertNotification(
          "agy-ip-dirty",
          t("notif.dirtyIpTitle"),
          t("notif.dirtyIpBody", { ip: ipPart })
        );
      }
      monitorState.ipStatus = "blocked";
      return;
    }

    if (st === "error") {
      if (monitorState.online && monitorState.ipStatus === "ok" && !monitorState.ipAlerted) {
        monitorState.ipAlerted = true;
        sendAlertNotification(
          "agy-ip-error",
          t("notif.connFailedTitle"),
          t("notif.connFailedBody")
        );
      }
      monitorState.ipStatus = "error";
      return;
    }

    // Healthy ("ok" or "reachable")
    monitorState.ipStatus = st;
    if (st === "ok") {
      monitorState.ipAlerted = false;
    }
  }

  async function pollHealthStatus() {
    if (monitorState.statusPolling) return;
    monitorState.statusPolling = true;
    try {
      const st = await api("/api/status");
      renderStatus(st);
    } catch (_) {
      if (monitorState.online && monitorState.apiReachable === true && !monitorState.userInitiatedShutdown) {
        monitorState.apiReachable = false;
        sendAlertNotification(
          "agy-app-down",
          t("notif.appDownTitle"),
          t("notif.appDownBody")
        );
      }
    } finally {
      monitorState.statusPolling = false;
    }
  }

  async function pollIPHealth() {
    if (monitorState.ipPolling || !monitorState.online || monitorState.apiReachable === false) return;
    monitorState.ipPolling = true;
    try {
      const ipRes = await api("/api/ip/check", { method: "POST" });
      renderIPReport(ipRes);
    } catch (e) {
      renderIPReport({ error: e.message });
    } finally {
      monitorState.ipPolling = false;
    }
  }

  window.addEventListener("offline", () => {
    monitorState.online = false;
    sendAlertNotification(
      "agy-net-offline",
      t("notif.netOfflineTitle"),
      t("notif.netOfflineBody")
    );
  });

  window.addEventListener("online", () => {
    monitorState.online = true;
    toast(t("notif.netOnlineToast"));
    pollHealthStatus();
    pollIPHealth();
  });

  let healthTimerId = null;
  let ipTimerId = null;
  function startHealthMonitoring() {
    updateNotifButton();
    stopHealthMonitoring();
    healthTimerId = setInterval(pollHealthStatus, 5000);
    ipTimerId = setInterval(pollIPHealth, 30000);
  }
  function stopHealthMonitoring() {
    if (healthTimerId) {
      clearInterval(healthTimerId);
      healthTimerId = null;
    }
    if (ipTimerId) {
      clearInterval(ipTimerId);
      ipTimerId = null;
    }
  }

  function applyStarPromptLinks(st) {
    if (!st || !st.star_prompt) return;
    if (typeof st.star_prompt.show === "boolean") {
      starPromptEligible = st.star_prompt.show;
    }
    if (st.star_prompt.github_url) {
      starGithubUrl = st.star_prompt.github_url;
      const ghLink = document.getElementById("link-top-gh");
      if (ghLink) ghLink.href = st.star_prompt.github_url;
    }
    if (st.star_prompt.telegram_url) {
      const tgLink = document.getElementById("link-top-tg");
      if (tgLink) tgLink.href = st.star_prompt.telegram_url;
    }
  }

  function hydrateFromCache() {
    const cachedStatus = readSessionJSON("agy_cache_status");
    const cachedPool = readSessionJSON("agy_cache_pool");
    const cachedAccounts = readSessionJSON("agy_cache_accounts");
    const cachedIP = readSessionJSON("agy_cache_ip");
    if (cachedStatus) {
      window.__lastStatus = cachedStatus;
      renderStatus(cachedStatus);
      applyStarPromptLinks(cachedStatus);
    }
    if (cachedPool) {
      window.__lastPool = cachedPool;
      renderPool(cachedPool);
    }
    if (cachedAccounts) {
      window.__lastAccounts = cachedAccounts;
      renderAccounts(cachedAccounts);
    }
    if (cachedIP) {
      window.__lastIPReport = cachedIP;
      renderIPReport(cachedIP);
    }
    const cachedUpdate = readSessionJSON("agy_cache_update");
    if (cachedUpdate && (!cachedStatus?.version || cachedUpdate.current === cachedStatus.version)) {
      renderUpdateResult(cachedUpdate, false);
    }
  }

  function shouldCheckUpdatesNow() {
    try {
      const last = Number(sessionStorage.getItem("agy_update_checked_at") || "0") || 0;
      return Date.now() - last >= 30 * 60 * 1000;
    } catch {
      return true;
    }
  }

  async function runStartupChecks() {
    const overlay = document.getElementById("startup-overlay");
    const stepEl = document.getElementById("startup-step");
    const alreadyBooted = (() => {
      try { return sessionStorage.getItem("agy_session_booted") === "1"; } catch { return false; }
    })();

    try {
      const savedTab = sessionStorage.getItem("agy_active_tab");
      if (savedTab) activateTab(savedTab);
    } catch {}

    hydrateFromCache();

    let initialStatus = window.__lastStatus || null;
    try {
      if (alreadyBooted) {
        if (overlay) overlay.classList.add("hidden");
        await refreshAll();
        initialStatus = window.__lastStatus || initialStatus;
        let prevBootID = "";
        try { prevBootID = sessionStorage.getItem("agy_server_boot_id") || ""; } catch {}
        if (initialStatus?.server_boot_id && initialStatus.server_boot_id !== prevBootID) {
          try { sessionStorage.setItem("agy_server_boot_id", initialStatus.server_boot_id); } catch {}
          if (!initialStatus.proxy_healthy) {
            await api("/api/proxy/enable", { method: "POST", body: JSON.stringify({ launch: false }) }).catch(() => {});
            await refreshAll();
            initialStatus = window.__lastStatus || initialStatus;
          }
        }
        applyStarPromptLinks(initialStatus);
      } else {
        if (stepEl) stepEl.textContent = t("boot.checkingServices");
        const [st, pool, accts] = await Promise.all([
          api("/api/status"),
          api("/api/vpn/pool"),
          api("/api/accounts"),
        ]);
        initialStatus = st;
        if (st?.server_boot_id) {
          try { sessionStorage.setItem("agy_server_boot_id", st.server_boot_id); } catch {}
        }
        applyStarPromptLinks(st);
        if (!st.proxy_healthy) {
          if (stepEl) stepEl.textContent = t("boot.startingProxy");
          await api("/api/proxy/enable", { method: "POST", body: JSON.stringify({ launch: false }) });
          await refreshAll();
        } else {
          window.__lastStatus = st;
          window.__lastPool = pool;
          window.__lastAccounts = accts;
          writeSessionJSON("agy_cache_status", st);
          writeSessionJSON("agy_cache_pool", pool);
          writeSessionJSON("agy_cache_accounts", accts);
          renderStatus(st);
          renderPool(pool);
          renderAccounts(accts);
          autoRefreshQuota(false);
        }
        try {
          sessionStorage.setItem("agy_session_booted", "1");
          document.documentElement.classList.add("agy-booted");
        } catch {}
      }
    } catch (e) {
      toast(t("toast.startupError", { err: e.message }), true);
    } finally {
      if (overlay) overlay.classList.add("hidden");
      if (initialStatus?.star_prompt?.show) {
        starPromptEligible = true;
      }
      maybePromptNotifications();
      startHealthMonitoring();
      pollIPHealth();
      refreshLogs();
      refreshTraffic();
      api("/api/vpn/scan/status").then((s) => {
        if (s?.state === "running") {
          updateScanProgress("running", s.completed || 0, s.total || 0, s.ok_count || 0);
        }
      }).catch(() => {});
      if (shouldCheckUpdatesNow()) {
        checkForUpdates();
      }
    }
  }

  window.addEventListener("agy:lang-change", () => {
    window.__lastExitOrg = "";
    if (window.__lastStatus) renderStatus(window.__lastStatus);
    if (window.__lastPool) renderPool(window.__lastPool);
    if (window.__lastAccounts) renderAccounts(window.__lastAccounts);
    if (window.__lastIPReport) renderIPReport(window.__lastIPReport);
    if (latestUpdate) renderUpdateResult(latestUpdate, false);
    updateNotifButton();
  });

  document.addEventListener("keydown", (ev) => {
    if (ev.key !== "Escape") return;
    if (!wizardModal?.classList.contains("hidden")) {
      document.getElementById("btn-wizard-close")?.click();
    } else if (!document.getElementById("star-support-modal")?.classList.contains("hidden")) {
      document.getElementById("star-support-modal")?.classList.add("hidden");
    } else if (!document.getElementById("notif-prompt-modal")?.classList.contains("hidden")) {
      document.getElementById("notif-prompt-modal")?.classList.add("hidden");
    }
  });

  document.getElementById("btn-run-google-diag")?.addEventListener("click", async () => {
    const out = document.getElementById("google-diag-output");
    const tsEl = document.getElementById("google-diag-checked-at");
    if (out) out.textContent = "Running Google diagnostics...";
    try {
      const res = await api("/api/diagnostics/google/run", { method: "POST" });
      if (tsEl && res.checked_at) tsEl.textContent = res.checked_at;
      const lines = (res.steps || []).map((s) => {
        const icon = s.ok ? "[OK]" : "[FAIL]";
        let line = `${icon} ${s.layer} (${s.target || "-"}) — ${s.summary} (${s.latency_ms || 0}ms)`;
        if (s.error_detail) {
          line += `\n     Code: ${s.error_detail.code} | ${s.error_detail.explanation}`;
          if (s.error_detail.suggestion) line += `\n     Tip: ${s.error_detail.suggestion}`;
        }
        return line;
      });
      if (out) out.textContent = lines.length ? lines.join("\n") : "No diagnostic steps returned.";
    } catch (e) {
      if (out) out.textContent = `Diagnostics failed: ${e.message}`;
    }
  });

  runStartupChecks();
})();
