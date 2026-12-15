const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const app = fs.readFileSync(path.join(__dirname, "dist/app.js"), "utf8");
const coreBlock = app.slice(
  app.indexOf("  let quotaRefreshInFlight = false;"),
  app.indexOf("  function isDirectIPClean()")
);
const quotaBlock = app.slice(
  app.indexOf("  function quotaRefreshIssue(quota)"),
  app.indexOf("  function formatMB(bytes)")
);

function createQuotaHarness(api, activeTab = "accounts") {
  const elements = new Map();
  const makeEl = () => {
    const classes = new Set();
    return {
      disabled: false,
      textContent: "",
      innerHTML: "",
      dataset: {},
      classList: {
        add(c) { classes.add(c); },
        remove(c) { classes.delete(c); },
        toggle(c, on) { on ? classes.add(c) : classes.delete(c); },
        contains(c) { return classes.has(c); },
      },
      addEventListener(ev, fn) { this[ev] = fn; },
    };
  };
  const refreshBtn = makeEl();
  const refreshQuotaBtn = makeEl();
  elements.set("btn-refresh", refreshBtn);
  elements.set("btn-refresh-quota", refreshQuotaBtn);

  const document = {
    hidden: false,
    getElementById(id) {
      return elements.get(id) || null;
    },
    querySelector(sel) {
      if (sel === ".tab.active") return { dataset: { tab: activeTab } };
      return null;
    },
    querySelectorAll() {
      return [];
    },
  };

  const toasts = [];
  const renderedAccounts = [];
  const store = new Map([["agy_last_quota_at", String(Date.now())]]);
  const ctx = vm.createContext({
    api,
    document,
    window: {},
    Date,
    setInterval: () => 0,
    esc: (s) => String(s),
    t: (key, vars) => (vars ? `${key}:${JSON.stringify(vars)}` : key),
    toast: (msg, isErr) => toasts.push({ msg, isErr: Boolean(isErr) }),
    writeSessionJSON() {},
    renderStatus() {},
    renderPool() {},
    renderAccounts(data) { renderedAccounts.push(data); },
    refreshLogs() {},
    refreshTraffic() {},
    sessionStorage: {
      getItem(k) { return store.has(k) ? store.get(k) : null; },
      setItem(k, v) { store.set(k, String(v)); },
    },
  });
  vm.runInContext(coreBlock + "\n" + quotaBlock, ctx);
  return { ctx, toasts, renderedAccounts, refreshBtn, refreshQuotaBtn };
}

test("explicit refreshAll on accounts tab forces live quota fetch bypassing 45s throttle", async () => {
  const calls = [];
  const h = createQuotaHarness(async (url, opts) => {
    calls.push({ url, body: opts?.body ? JSON.parse(opts.body) : null });
    if (url === "/api/status") return {};
    if (url === "/api/vpn/pool") return {};
    if (url === "/api/accounts") {
      return {
        active: { signed_in: true, profile_name: "work", email: "work@example.com" },
        accounts: [{
          name: "work",
          email: "work@example.com",
          active: true,
          quota: { observed_at: "2026-12-15T00:00:00Z", groups: [{ id: "gemini", buckets: [{ window: "weekly", remaining_percent: 90 }] }] },
        }],
      };
    }
    if (url === "/api/accounts/quota") {
      return {
        active: { signed_in: true, profile_name: "work", email: "work@example.com" },
        accounts: [{
          name: "work",
          email: "work@example.com",
          active: true,
          quota: { observed_at: "2026-12-15T06:00:00Z", groups: [{ id: "gemini", buckets: [{ window: "weekly", remaining_percent: 45 }] }] },
        }],
      };
    }
    return {};
  }, "accounts");

  await h.ctx.refreshAll({ forceQuota: true });

  const quotaCall = calls.find((c) => c.url === "/api/accounts/quota");
  assert.ok(quotaCall, "expected /api/accounts/quota to be called even within 45s throttle");
  assert.deepEqual(quotaCall.body, { if_stale: false });
  const last = h.renderedAccounts[h.renderedAccounts.length - 1];
  assert.equal(last.accounts[0].quota.groups[0].buckets[0].remaining_percent, 45);
});

test("Refresh Credits button preserves unsaved active quota and reports deferred active account", async () => {
  const calls = [];
  const h = createQuotaHarness(async (url) => {
    calls.push(url);
    if (url === "/api/accounts/quota") {
      return {
        active: {
          signed_in: true,
          email: "unsaved@example.com",
          fingerprint: "fp-unsaved",
          quota: {
            observed_at: "2026-12-15T06:00:00Z",
            groups: [{ id: "gemini", buckets: [{ window: "weekly", remaining_percent: 60 }] }],
          },
        },
        accounts: [{
          name: "active",
          email: "active@example.com",
          active: true,
          quota: {
            observed_at: "2026-12-15T04:00:00Z",
            refresh_error: "OAuth refresh deferred while Antigravity is running or changing accounts",
            groups: [{ id: "gemini", buckets: [{ window: "weekly", remaining_percent: 80 }] }],
          },
        }],
      };
    }
    return {};
  }, "accounts");

  await h.refreshQuotaBtn.click();

  assert.equal(calls.includes("/api/accounts"), false, "should not overwrite quota response with cached /api/accounts");
  const last = h.renderedAccounts[h.renderedAccounts.length - 1];
  assert.equal(last.active.quota.groups[0].buckets[0].remaining_percent, 60);
  assert.deepEqual(h.toasts, [{ msg: "acct.quotaPartialDeferred", isErr: true }]);

  const html = h.ctx.renderQuotaCell(last.accounts[0].quota);
  assert.match(html, /80%/);
  assert.match(html, /acct\.refreshDeferred/);
});

test("late manual quota response cannot undo a completed switch", async () => {
  let finish;
  const pending = new Promise(resolve => { finish = resolve; });
  const h = createQuotaHarness(async url => {
    if (url === "/api/accounts/quota") return pending;
    if (url === "/api/accounts") return { active: { profile_name: "new" }, accounts: [] };
    return {};
  });
  const refresh = h.refreshQuotaBtn.click();
  await h.ctx.switchAccountProfile("new");
  finish({ active: { profile_name: "old" }, accounts: [] });
  await refresh;
  assert.equal(h.renderedAccounts.at(-1).active.profile_name, "new");
  assert.equal(h.refreshQuotaBtn.disabled, false);
  assert.equal(h.toasts.length, 1);
});

test("dashboard marks cached quota after a refresh failure", () => {
  const h = createQuotaHarness(async () => ({}));
  const html = h.ctx.renderDashQuotaPills({
    refresh_error: "timeout",
    groups: [{id: "gemini", buckets: [{window: "weekly", remaining_percent: 66}]}],
  });
  assert.match(html, /66%/);
  assert.match(html, /acct\.cachedRefreshFailed/);
});
