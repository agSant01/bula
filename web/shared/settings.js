import { Call } from "/wails/runtime.js";
import { closeSettings, onLeavingSettings, openSettings, settingsShown } from "./screens.js";

const $ = (id) => document.getElementById(id);
const call = (method, ...args) => Call.ByName("github.com/gsantiago/bulla/internal/ui.HostService." + method, ...args);

let view = null;
let saved = null;
let loaded = false;
let draftProvider = "cloudflare";
let saveTimer = 0;
let saveChain = Promise.resolve();
let savedKey = "";

const saveWait = 180;

function fileKey(file) {
  return JSON.stringify(file);
}

function rememberFile(file) {
  savedKey = fileKey(file);
}

function afterPaint(fn) {
  requestAnimationFrame(() => setTimeout(fn, 0));
}

const providerCopy = {
  cloudflare: { title: "cloudflared", icon: "cloud", blurb: "Works from any network." },
  p2p: { title: "P2P", icon: "wifi", blurb: "Direct Bula-to-Bula. Browsers stay on this Wi-Fi." },
  wormhole: { title: "Magic Wormhole (Bula to Bula)", icon: "splice", blurb: "The other computer must run Bula, not a phone browser. One peer. Live files." },
  ngrok: { title: "ngrok", icon: "ngrok", blurb: "Any network, through your ngrok. Terminating TLS (not passthrough, not CNSA 2.0)." },
};

export function currentProvider() {
  return draftProvider || "cloudflare";
}

function errorText(err) {
  return String(err?.message || err);
}

function choice(name) {
  return document.querySelector(`input[name="${name}"]:checked`)?.value;
}

function setRadio(name, value) {
  const input = document.querySelector(`input[name="${name}"][value="${value}"]`);
  if (input) input.checked = true;
}

function cfMode() {
  return choice("cf-mode") || "quick";
}

function setCfMode(value, idleToo) {
  setRadio("cf-mode", value);
  if (idleToo) setRadio("idle-cf-mode", value);
}

function setJoinMode(value, idleToo) {
  if (value === "ticket-handoff") value = "token-handoff";
  setRadio("join-mode", value);
  if (idleToo) setRadio("mode", value);
}

function setProvider(value) {
  draftProvider = value || "cloudflare";
  markDefault(draftProvider);
  showIdleProvider();
  if (loaded) showIdleMode();
  const probe = view?.reach?.[draftProvider];
  if (probe) paintReachOne(draftProvider, probe, true);
}

function showIdleProvider() {
  const name = currentProvider();
  const info = providerCopy[name] || providerCopy.cloudflare;
  const icon = $("idle-provider-icon");
  if (icon) icon.setAttribute("href", "/shared/sprite.svg#" + info.icon);
  if ($("idle-provider-name")) $("idle-provider-name").textContent = info.title;
  if ($("idle-provider-blurb")) $("idle-provider-blurb").textContent = info.blurb;
  const dot = $("idle-provider-dot");
  if (dot) {
    dot.dataset.reachDot = name;
    dot.hidden = true;
    dot.classList.remove("is-bad");
    dot.title = "";
  }
}

function markDefault(value) {
  for (const btn of document.querySelectorAll(".settings-nav [data-provider]")) {
    const mark = btn.querySelector(".is-default");
    if (mark) mark.hidden = btn.dataset.provider !== value;
  }
  for (const status of document.querySelectorAll(".provider-status")) {
    const btn = status.querySelector("[data-use-provider]");
    status.hidden = !btn || btn.dataset.useProvider === value;
  }
}

function cloudflareFrom(file) {
  return file?.providers?.cloudflare || file?.tunnel?.cloudflare || {};
}

function fileFromSettings() {
  const prev = saved?.file || view?.file || {};
  return {
    mode: (draftProvider || prev.provider) === "wormhole" ? "phone-join" : (choice("join-mode") || prev.mode || "phone-join"),
    provider: draftProvider || prev.provider || "cloudflare",
    providers: {
      cloudflare: {
        mode: cfMode(),
        hostname: $("cf-hostname").value.trim(),
        name: $("cf-name").value.trim(),
        binary: $("cf-binary").value.trim(),
      },
      p2p: {},
      wormhole: {
        helper: $("wh-helper")?.value.trim() || "",
      },
      ngrok: {
        binary: $("ngrok-binary")?.value.trim() || "",
        domain: $("ngrok-domain")?.value.trim() || "",
      },
    },
    network: {
      port: Number($("net-port").value) || 0,
      interface: $("net-iface")?.value || "",
    },
  };
}

function fileFromIdle() {
  const prev = saved?.file || view?.file || {};
  const cf = cloudflareFrom(prev);
  return {
    mode: currentProvider() === "wormhole" ? "phone-join" : (choice("mode") || prev.mode || "phone-join"),
    provider: currentProvider() || prev.provider || "cloudflare",
    providers: {
      cloudflare: {
        mode: choice("idle-cf-mode") || cf.mode || "quick",
        hostname: cf.hostname || "",
        name: cf.name || "",
        binary: cf.binary || "",
      },
      p2p: {},
      wormhole: prev.providers?.wormhole || { helper: "" },
      ngrok: prev.providers?.ngrok || { binary: "ngrok", domain: "" },
    },
    network: prev.network || { port: 0, interface: "" },
  };
}

function showNamedFields() {
  const named = cfMode() === "named";
  $("named-fields").hidden = !named;
}

function showIdleMode() {
  const tunnel = currentProvider() === "cloudflare";
  $("idle-cf-mode").hidden = !loaded || !tunnel;
  if (!tunnel) $("cf-login").hidden = true;
  const choices = $("idle-choices");
  if (choices) choices.hidden = !loaded;
  showJoinCopy();
}

function showJoinCopy() {
  const wormhole = currentProvider() === "wormhole";
  if (wormhole) setJoinMode("phone-join", true);
  if ($("idle-join")) $("idle-join").hidden = wormhole;
  if ($("idle-wormhole-join")) $("idle-wormhole-join").hidden = !wormhole;
  if ($("settings-join")) $("settings-join").hidden = wormhole;
  if ($("settings-wormhole-join")) $("settings-wormhole-join").hidden = !wormhole;
  for (const btn of document.querySelectorAll(`.settings-nav [data-pane="join"]`)) {
    btn.hidden = wormhole;
  }
  const joinPane = document.querySelector(`[data-settings="join"]`);
  if (wormhole && joinPane && !joinPane.hidden) showPane("wormhole");
}

function paintReachOne(name, probe, tested) {
  const ok = !!probe?.ok;
  const detail = probe?.detail || "";
  for (const el of document.querySelectorAll(`[data-reach-dot="${name}"]`)) {
    const onIdle = !!el.closest("#idle");
    el.classList.toggle("is-bad", !ok);
    el.title = detail;
    if (ok) el.hidden = false;
    else if (onIdle) el.hidden = true;
    else el.hidden = !tested && !detail;
  }
  for (const el of document.querySelectorAll(`[data-reach-detail="${name}"]`)) {
    el.textContent = detail;
  }
}

function paintReach(reach) {
  for (const name of ["cloudflare", "p2p", "wormhole", "ngrok"]) {
    const probe = reach?.[name] || {};
    paintReachOne(name, probe, !!(probe.ok || probe.detail));
  }
}

function markLoaded() {
  loaded = true;
  showIdleMode();
}

function scheduleSave(wait) {
  if (!loaded) return;
  clearTimeout(saveTimer);
  saveTimer = setTimeout(() => {
    saveTimer = 0;
    saveChain = saveChain.then(() => writeNow(), () => writeNow());
  }, wait ?? saveWait);
}

function currentFile() {
  return settingsShown() ? fileFromSettings() : fileFromIdle();
}

function applyStatus(next) {
  if (!next) return;
  const file = (loaded ? currentFile() : next.file) || next.file;
  view = { ...next, file };
  if (saved) saved = { ...saved, file: saved.file || file };
  $("settings-sharing").hidden = !next.sharing;
  if (next.path) $("settings-path").textContent = next.path;
  if (next.ingress) $("settings-ingress").textContent = next.ingress;
  showAccount({ ...view, file });
  showLogin({ ...view, file });
  paintReach(next.reach);
  paintIdentity(next.identity);
}

async function writeNow(file) {
  if (!loaded) return false;
  file = file || currentFile();
  if (fileKey(file) === savedKey) return true;
  $("settings-error").textContent = "";
  try {
    await call("SaveSettings", file);
    rememberFile(file);
    if (view) view = { ...view, file };
    if (saved) saved = { ...saved, file };
    showLogin({ ...(view || {}), file });
    showIdleMode();
    return true;
  } catch (err) {
    $("settings-error").textContent = errorText(err);
    return false;
  }
}

function probedAccount(account) {
  return !!(account?.installed || account?.loggedIn || account?.detail);
}

function showLogin(next) {
  const named = (next?.file?.providers?.cloudflare?.mode || "quick") === "named";
  const tunnel = (next?.file?.provider || currentProvider()) === "cloudflare";
  const account = next?.cloudflared || {};
  const need = loaded && tunnel && named && probedAccount(account) && !account.loggedIn;
  $("cf-login").hidden = !need;
  if (!need) return;
  $("cf-login-text").textContent = account.detail || "cloudflared is not logged in. A named tunnel needs that.";
}

function showAccount(next) {
  const account = next.cloudflared || {};
  if (!probedAccount(account)) return;
  const named = next.file.providers.cloudflare.mode === "named";
  if (!account.installed) {
    $("cf-account-text").textContent = account.detail || "cloudflared is not installed.";
  } else if (account.loggedIn) {
    $("cf-account-text").textContent = named
      ? "Logged in. A named tunnel can start."
      : "Logged in. trycloudflare does not need this, but a named tunnel will.";
  } else {
    $("cf-account-text").textContent = named
      ? (account.detail || "cloudflared is not logged in. A named tunnel needs that.")
      : "Not logged in. Log in before using a named tunnel.";
  }
  $("settings-login").hidden = account.loggedIn;
}

function fillInterfaces(next) {
  const nics = next.interfaces || [];
  const select = $("net-iface");
  if (!select) return;
  const current = next.file.network?.interface || "";
  select.replaceChildren();
  const any = document.createElement("option");
  any.value = "";
  any.textContent = "Any interface";
  select.append(any);
  for (const nic of nics) {
    const opt = document.createElement("option");
    opt.value = nic.name;
    opt.textContent = nic.name + " · " + nic.ip;
    select.append(opt);
  }
  if (current && [...select.options].some((o) => o.value === current)) select.value = current;
}

function fillForm(next) {
  view = next;
  saved = next;
  const file = next.file;
  const cf = cloudflareFrom(file);
  $("cf-hostname").value = cf.hostname || "";
  $("cf-name").value = cf.name || "bula";
  $("cf-binary").value = cf.binary || "cloudflared";
  if ($("wh-helper")) $("wh-helper").value = file.providers?.wormhole?.helper || "";
  if ($("ngrok-binary")) $("ngrok-binary").value = file.providers?.ngrok?.binary || "ngrok";
  if ($("ngrok-domain")) $("ngrok-domain").value = file.providers?.ngrok?.domain || "";
  $("net-port").value = file.network?.port || "";
  setCfMode(cf.mode || "quick", true);
  setProvider(file.provider || "cloudflare");
  setJoinMode(file.mode || "phone-join", true);
  fillInterfaces(next);
  $("settings-path").textContent = next.path;
  $("settings-ingress").textContent = next.ingress;
  $("settings-sharing").hidden = !next.sharing;
  $("settings-error").textContent = "";
  showNamedFields();
  markLoaded();
  showLogin(next);
  showAccount(next);
  paintReach(next.reach);
  paintIdentity(next.identity);
  rememberFile(fileFromSettings());
}

function paintIdentity(identity) {
  if (!identity) return;
  if ($("identity-name")) $("identity-name").textContent = identity.name || "";
  const fp = $("identity-fp");
  if (fp) {
    fp.textContent = identity.fingerprint || "";
    fp.title = identity.fingerprint || "";
  }
  const prevWrap = $("identity-previous");
  const prevFp = $("identity-prev-fp");
  const prevUntil = $("identity-prev-until");
  const previous = identity.previousFingerprint || "";
  if (prevWrap) prevWrap.hidden = !previous;
  if (prevFp) {
    prevFp.textContent = previous;
    prevFp.title = previous;
  }
  if (prevUntil) {
    prevUntil.textContent = identity.previousUntil
      ? " until " + new Date(identity.previousUntil * 1000).toLocaleString()
      : "";
  }
}

async function rotateIdentity() {
  const btn = $("rotate-identity");
  $("settings-error").textContent = "";
  if (btn) {
    btn.disabled = true;
    btn.classList.add("is-busy");
  }
  try {
    const next = await call("RotateIdentity");
    paintIdentity(next);
    if (view) view = { ...view, identity: next };
  } catch (err) {
    $("settings-error").textContent = "Couldn't rotate identity. " + errorText(err);
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.classList.remove("is-busy");
    }
  }
}

export async function refreshSettings() {
  const next = await call("Settings");
  if (!loaded) {
    fillForm(next);
    return next;
  }
  applyStatus(next);
  return next;
}

export async function refreshReach() {
  const next = await call("SettingsReach");
  applyStatus(next);
  return next;
}

function showSettingsPage() {
  showPane(currentProvider());
  openSettings();
  afterPaint(() => {
    refreshSettings().catch((err) => {
      $("settings-error").textContent = "Couldn't load settings. " + errorText(err);
    });
    refreshReach().catch(() => {});
  });
}

async function saveIdle() {
  clearTimeout(saveTimer);
  saveTimer = 0;
  await saveChain;
  return writeNow();
}

async function setQuick() {
  $("idle-error").textContent = "";
  setCfMode("quick", true);
  showNamedFields();
  await saveIdle();
}

async function testReach(provider) {
  const btn = document.querySelector(`[data-test-reach="${provider}"]`);
  $("settings-error").textContent = "";
  if (btn) {
    btn.disabled = true;
    btn.classList.add("is-busy");
  }
  $("load-bar").hidden = false;
  try {
    const probe = await call("TestReach", provider, fileFromSettings());
    paintReachOne(provider, probe || {}, true);
  } catch (err) {
    paintReachOne(provider, { ok: false, detail: errorText(err) }, true);
    $("settings-error").textContent = errorText(err);
  } finally {
    $("load-bar").hidden = true;
    if (btn) {
      btn.disabled = false;
      btn.classList.remove("is-busy");
    }
  }
}

async function login() {
  const btn = settingsShown() ? $("settings-login") : $("login-cf");
  $("idle-error").textContent = "";
  $("settings-error").textContent = "";
  btn.disabled = true;
  btn.classList.add("is-busy");
  $("load-bar").hidden = false;
  try {
    await call("LoginCloudflared");
    await refreshReach();
  } catch (err) {
    const text = "Couldn't finish cloudflared login. " + errorText(err);
    if (settingsShown()) $("settings-error").textContent = text;
    else $("idle-error").textContent = text;
  } finally {
    $("load-bar").hidden = true;
    btn.disabled = false;
    btn.classList.remove("is-busy");
  }
}

export async function saveIdleChoices() {
  return saveIdle();
}

export async function prepareShare() {
  const next = await refreshReach();
  if ((next.file.provider || "cloudflare") !== "cloudflare") return next;
  const cf = next.file.providers.cloudflare;
  if (cf.mode !== "named") return next;
  if (!cf.hostname) {
    openSettings();
    showPane("cloudflare");
    $("settings-error").textContent = "A named tunnel needs a hostname.";
    $("cf-hostname").focus();
    throw new Error("A named tunnel needs a hostname.");
  }
  if (!next.cloudflared.loggedIn) {
    showLogin(next);
    throw new Error(next.cloudflared.detail || "cloudflared is not logged in");
  }
  return next;
}

function showPane(name) {
  for (const pane of document.querySelectorAll("[data-settings]")) {
    pane.hidden = pane.dataset.settings !== name;
  }
  for (const btn of document.querySelectorAll(".settings-nav [data-pane]")) {
    btn.setAttribute("aria-pressed", btn.dataset.pane === name);
  }
}

export function bindSettings() {
  onLeavingSettings(() => {
    clearTimeout(saveTimer);
    saveTimer = 0;
    const file = fileFromSettings();
    saveChain = saveChain.then(() => writeNow(file), () => writeNow(file));
  });
  $("tab-settings").addEventListener("click", () => {
    if (settingsShown()) {
      closeSettings();
      return;
    }
    showSettingsPage();
  });
  $("open-settings").addEventListener("click", () => $("tab-settings").click());
  $("change-provider").addEventListener("click", showSettingsPage);
  $("login-cf").addEventListener("click", login);
  $("settings-login").addEventListener("click", login);
  $("rotate-identity")?.addEventListener("click", rotateIdentity);
  $("use-quick").addEventListener("click", setQuick);
  $("settings").addEventListener("submit", (e) => {
    e.preventDefault();
    scheduleSave(0);
  });
  for (const btn of document.querySelectorAll(".settings-nav [data-pane]")) {
    btn.addEventListener("click", () => showPane(btn.dataset.pane));
  }
  for (const btn of document.querySelectorAll("[data-test-reach]")) {
    btn.addEventListener("click", () => testReach(btn.dataset.testReach));
  }
  for (const btn of document.querySelectorAll("[data-use-provider]")) {
    btn.addEventListener("click", () => {
      setProvider(btn.dataset.useProvider);
      scheduleSave(0);
    });
  }
  for (const input of document.querySelectorAll(`input[name="mode"]`)) {
    input.addEventListener("change", () => {
      setJoinMode(input.value, true);
      scheduleSave(0);
    });
  }
  for (const input of document.querySelectorAll(`input[name="join-mode"]`)) {
    input.addEventListener("change", () => {
      setJoinMode(input.value, false);
      scheduleSave(0);
    });
  }
  for (const input of document.querySelectorAll(`input[name="idle-cf-mode"]`)) {
    input.addEventListener("change", () => {
      setCfMode(input.value, true);
      showNamedFields();
      if (input.value === "named" && !$("cf-hostname").value.trim()) {
        openSettings();
        showPane("cloudflare");
        $("cf-hostname").focus();
        $("settings-error").textContent = "A named tunnel needs a hostname.";
        return;
      }
      scheduleSave(0);
    });
  }
  for (const input of document.querySelectorAll(`input[name="cf-mode"]`)) {
    input.addEventListener("change", () => {
      setCfMode(input.value, false);
      showNamedFields();
      scheduleSave(0);
    });
  }
  for (const id of ["cf-hostname", "cf-name", "cf-binary", "wh-helper", "ngrok-binary", "ngrok-domain", "net-port", "net-iface"]) {
    $(id)?.addEventListener("input", () => scheduleSave(saveWait));
    $(id)?.addEventListener("change", () => scheduleSave(0));
  }
  refreshSettings()
    .then(() => refreshReach())
    .catch(() => {});
}
