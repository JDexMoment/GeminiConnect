const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const app = fs.readFileSync(path.join(__dirname, "dist/app.js"), "utf8");
const switchUI = app.slice(
  app.indexOf("  let accountsRenderVersion = 0;"),
  app.indexOf("  function formatSavedAt(iso)")
);

function makeBtn(attrs) {
  const classes = new Set(attrs.active ? ["is-active"] : []);
  const attrMap = {};
  return {
    dataset: { ...attrs.dataset },
    disabled: false,
    innerHTML: "",
    classList: {
      toggle(name, on) { on ? classes.add(name) : classes.delete(name); },
      contains(name) { return classes.has(name); },
    },
    setAttribute(k, v) { attrMap[k] = String(v); },
    getAttribute(k) { return attrMap[k]; },
  };
}

function createSwitchHarness(api, refreshAllImpl = async () => {}) {
  const saveBtn = { disabled: false };
  const dashPersonal = makeBtn({ dataset: { dashAcctSwitch: "personal" }, active: true });
  const dashWork = makeBtn({ dataset: { dashAcctSwitch: "work" }, active: false });
  const tablePersonal = makeBtn({ dataset: { acctSwitch: "personal" }, active: true });
  const tableWork = makeBtn({ dataset: { acctSwitch: "work" }, active: false });
  const delWork = makeBtn({ dataset: {} });

  const document = {
    getElementById(id) {
      return id === "btn-account-save" ? saveBtn : null;
    },
    querySelectorAll(selector) {
      if (selector.includes("[data-acct-del]")) {
        return [dashPersonal, dashWork, tablePersonal, tableWork, delWork];
      }
      if (selector.includes("[data-acct-switch]")) {
        return [dashPersonal, dashWork, tablePersonal, tableWork];
      }
      return [];
    },
  };

  const toasts = [];
  const ctx = vm.createContext({
    api,
    document,
    esc: (s) => String(s),
    t: (key, vars) => (vars && vars.name ? `${key}:${vars.name}` : key),
    toast: (msg, isErr) => toasts.push({ msg, isErr: Boolean(isErr) }),
    refreshAll: refreshAllImpl,
  });
  vm.runInContext(switchUI, ctx);
  ctx.syncAccountSwitchButtons();
  return {
    ctx,
    toasts,
    saveBtn,
    dashPersonal,
    dashWork,
    tablePersonal,
    tableWork,
    delWork,
  };
}

test("switching an account shows loading state and disables account controls until completion", async () => {
  let resolveSwitch;
  let refreshCount = 0;
  const switchPromise = new Promise((resolve) => { resolveSwitch = resolve; });
  const h = createSwitchHarness(
    async (url) => {
      assert.equal(url, "/api/accounts/switch");
      return switchPromise;
    },
    async () => {
      refreshCount++;
      h.dashPersonal.classList.toggle("is-active", false);
      h.tablePersonal.classList.toggle("is-active", false);
      h.dashWork.classList.toggle("is-active", true);
      h.tableWork.classList.toggle("is-active", true);
      h.ctx.syncAccountSwitchButtons();
    }
  );

  const op = h.ctx.switchAccountProfile("work");

  // Immediately enters loading state
  assert.equal(h.saveBtn.disabled, true);
  assert.equal(h.delWork.disabled, true);
  assert.equal(h.dashWork.disabled, true);
  assert.equal(h.dashWork.classList.contains("is-switching"), true);
  assert.equal(h.dashWork.getAttribute("aria-busy"), "true");
  assert.match(h.dashWork.innerHTML, /acct-btn-spinner/);
  assert.match(h.dashWork.innerHTML, /acct\.switching/);

  assert.equal(h.tableWork.classList.contains("is-switching"), true);
  assert.equal(h.tableWork.getAttribute("aria-busy"), "true");
  assert.match(h.tableWork.innerHTML, /acct-btn-spinner/);
  assert.equal(h.dashPersonal.classList.contains("is-switching"), false);

  resolveSwitch({});
  await op;

  assert.equal(refreshCount, 1);
  assert.equal(h.saveBtn.disabled, false);
  assert.equal(h.delWork.disabled, false);
  assert.equal(h.dashWork.disabled, false);
  assert.equal(h.dashWork.classList.contains("is-switching"), false);
  assert.equal(h.dashWork.getAttribute("aria-busy"), "false");
  assert.equal(h.dashWork.innerHTML, "btn.active");
  assert.equal(h.tableWork.innerHTML, "btn.active");
  assert.deepEqual(h.toasts, [{ msg: "acct.switched:work", isErr: false }]);
});

test("failed account switch clears loading state and restores switch buttons", async () => {
  const h = createSwitchHarness(async () => {
    throw new Error("switch failed");
  });

  await h.ctx.switchAccountProfile("work");

  assert.equal(h.saveBtn.disabled, false);
  assert.equal(h.dashWork.disabled, false);
  assert.equal(h.dashWork.classList.contains("is-switching"), false);
  assert.equal(h.dashWork.getAttribute("aria-busy"), "false");
  assert.equal(h.dashWork.innerHTML, "btn.switch");
  assert.equal(h.tableWork.innerHTML, "btn.switch");
  assert.deepEqual(h.toasts, [{ msg: "switch failed", isErr: true }]);
});
