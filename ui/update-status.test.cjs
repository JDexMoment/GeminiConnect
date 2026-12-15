const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const app = fs.readFileSync(path.join(__dirname, "dist/app.js"), "utf8");
const updateUI = app.slice(app.indexOf("  let latestUpdate = null;"), app.indexOf("  const diagCopyBtn"));

function dashboard(api) {
  const elements = new Map();
  const document = {
    getElementById(id) {
      if (!elements.has(id)) {
        const classes = new Set();
        elements.set(id, {
          textContent: "",
          classList: {
            toggle(name, on) { on ? classes.add(name) : classes.delete(name); },
            remove(name) { classes.delete(name); },
            contains(name) { return classes.has(name); },
          },
          addEventListener(event, callback) { this[event] = callback; },
        });
      }
      return elements.get(id);
    },
  };
  const ctx = vm.createContext({
    api, document, t: (key) => key, toast() {}, writeSessionJSON() {},
    setTimeout: (callback) => queueMicrotask(callback),
    sessionStorage: { setItem() {} },
  });
  vm.runInContext(updateUI, ctx);
  return { ctx, get: document.getElementById };
}

test("a startup check that returns an error shows failure, not up to date", async () => {
  const { ctx, get } = dashboard(async () => ({
    status: "error", current: "v2.3.1", latest: "v2.3.2", error: "missing signature",
  }));
  await ctx.checkForUpdates();
  assert.equal(get("update-badge").textContent, "diag.updateCheckFailed");
  assert.equal(get("diag-footer-status").textContent, "diag.updateCheckFailedFooter");
});

test("a failed request updates the status after a previous successful check", async () => {
  const { ctx, get } = dashboard(async () => { throw new Error("offline"); });
  ctx.renderUpdateResult({ status: "ok", current: "v2.3.1" }, false);
  assert.equal(get("update-badge").textContent, "diag.upToDateVer");
  await get("btn-check-update").click();
  assert.equal(get("update-badge").textContent, "diag.updateCheckFailed");
  assert.match(get("update-output").textContent, /offline/);
});

test("an available release is visible in the header before staging finishes", () => {
  const { ctx, get } = dashboard();
  ctx.renderUpdateResult({ status: "ok", latest: "v2.3.2", update_available: true }, false);
  assert.equal(get("btn-topbar-update").classList.contains("hidden"), false);
  assert.equal(get("btn-topbar-update-text").textContent, "topbar.updateAvailable");
});

test("the header shows readiness only after the staging operation verifies the download", async () => {
  let finishDownload;
  let statusRequested;
  const completed = new Promise((resolve) => { finishDownload = resolve; });
  const pollingStarted = new Promise((resolve) => { statusRequested = resolve; });
  const { ctx, get } = dashboard(async (url) => {
    if (url === "/api/update/stage") return { operation_id: "download-1", state: "downloading" };
    if (url === "/api/update/status") {
      statusRequested();
      return completed;
    }
    throw new Error(`Unexpected request: ${url}`);
  });
  const result = { status: "ok", update_available: true, asset_url: "test-binary" };
  ctx.renderUpdateResult(result, false);
  const staging = ctx.stageUpdateInBackground(result);
  await pollingStarted;
  assert.equal(get("btn-topbar-update").disabled, true);
  assert.equal(get("btn-topbar-update-text").textContent, "topbar.updateAvailable");
  finishDownload({ operation_id: "download-1", state: "completed", sha256_verified: true });
  await staging;
  assert.equal(get("btn-topbar-update").disabled, false);
  assert.equal(get("btn-topbar-update-text").textContent, "topbar.updateReady");
});
