import { Call, Clipboard, Events } from "/wails/runtime.js";
import { bindChat, emptyInbox, paintChat, threadFor } from "./chat.js";
import { countFiles, deviceRow, fileRow, icon, paintShareConnection, totalSize } from "./format.js";
import { isShown, openTab, setScreen } from "./screens.js";
import { bindSettings, currentProvider, prepareShare, saveIdleChoices } from "./settings.js";

const $ = (id) => document.getElementById(id);
const startBtn = $("start");
const call = (method, ...args) => Call.ByName("github.com/gsantiago/bula/internal/ui.HostService." + method, ...args);

const refreshEvery = 1000;

const reachText = {
  tunnel: "Works on any network, through cloudflared.",
  ngrok: "Works on any network, through ngrok. ngrok http terminates TLS (not passthrough, not CNSA 2.0). They can see paths, proof, and pinProof, not the PIN digits. Files stay encrypted.",
  wormhole: "The other computer must run Bula, not a phone browser. One peer. Live files.",
  lan: "Direct Bula-to-Bula. Browsers stay on this Wi-Fi. The browser warns about the certificate, so continue only if you trust this network.",
  device: "No local network was found, so this only opens on this computer.",
};

const wanProviders = new Set(["cloudflare", "ngrok", "wormhole"]);

let picked = [];
let session = null;
let refreshing = null;
let inbox = emptyInbox();
let chatPeer = "";
let chatting = null;
const chatRead = new Map();

function errorText(err) {
  return String(err?.message || err);
}

function choice(name) {
  return document.querySelector(`input[name="${name}"]:checked`).value;
}

function renderPicked() {
  const names = picked.map((path) => path.split("/").pop());
  $("picked-title").textContent = picked.length === 0 ? "Drop files or folders here"
    : picked.length === 1 ? "1 item ready" : picked.length + " items ready";
  $("picked-names").textContent = names.join(", ") || "Or start now and add them later.";
  $("clear-picked").hidden = picked.length === 0;
}

function pick(paths) {
  picked = [...new Set([...picked, ...paths])];
  renderPicked();
}

async function pickWith(method) {
  try {
    pick(await call(method) || []);
  } catch (err) {
    $("idle-error").textContent = "Couldn't open the file picker: " + errorText(err);
  }
}

async function startShare() {
  const provider = currentProvider();
  const local = !wanProviders.has(provider);
  startBtn.disabled = true;
  startBtn.classList.add("is-busy");
  $("load-bar").hidden = false;
  startBtn.textContent = provider === "cloudflare" ? "Connecting through cloudflared…"
    : provider === "ngrok" ? "Connecting through ngrok…"
      : provider === "wormhole" ? "Starting Magic Wormhole…"
        : "Starting…";
  $("idle-error").textContent = "";
  try {
    try {
      await saveIdleChoices();
      if (provider === "cloudflare") await prepareShare();
    } catch (err) {
      $("idle-error").textContent = errorText(err);
      return;
    }
    await call("StartShare", picked, local, provider === "wormhole" ? "phone-join" : choice("mode"));
    showLive(await call("Current"));
    picked = [];
    renderPicked();
  } catch (err) {
    $("idle-error").textContent = errorText(err);
  } finally {
    $("load-bar").hidden = true;
    startBtn.disabled = false;
    startBtn.classList.remove("is-busy");
    startBtn.textContent = "Start sharing";
  }
}

// change runs an action on the live share and shows the result at once.
async function change(problem, action) {
  $("live-error").hidden = true;
  try {
    await action();
    await refresh();
  } catch (err) {
    $("live-error").textContent = problem + " " + errorText(err);
    $("live-error").hidden = false;
  }
}

function addFiles(paths) {
  return change("Couldn't add that, so nothing changed.", () => call("AddFiles", paths));
}

function pickAndAdd(method) {
  return change("Couldn't add files.", async () => {
    const paths = await call(method);
    if (paths?.length) await call("AddFiles", paths);
  });
}

// CSP default-src 'self' blocks data: images, so draw the QR inline.
function paintQR(svg) {
  const el = $("qr");
  if (!el) return;
  el.replaceChildren();
  if (!svg) return;
  const parsed = new DOMParser().parseFromString(svg, "image/svg+xml");
  const node = parsed.documentElement;
  if (node?.localName !== "svg") return;
  node.setAttribute("width", "100%");
  node.removeAttribute("height");
  node.style.display = "block";
  node.style.height = "auto";
  node.style.aspectRatio = "1";
  el.style.overflow = "hidden";
  el.append(document.importNode(node, true));
}

function showLive(next) {
  session = next;
  const phoneReach = next.reach !== "wormhole";
  const joinMode = phoneReach ? next.mode : "phone-join";
  for (const part of document.querySelectorAll("[data-mode]")) part.hidden = part.dataset.mode !== joinMode;
  for (const el of document.querySelectorAll("[data-phone-reach]")) el.hidden = !phoneReach;
  paintQR(phoneReach ? next.qrSVG : "");
  $("reach").textContent = reachText[next.reach] || "";
  const other = $("other-computer");
  if (other) {
    other.textContent = phoneReach
      ? "Open this address in a browser or in Bula, then enter the words and the PIN."
      : "The other computer must run Bula and enter the words and the PIN. No public address.";
  }
  const pinNote = $("pin-note");
  if (pinNote) {
    pinNote.textContent = phoneReach
      ? "The QR and link carry the words, not the PIN."
      : "The other Bula needs the words and this PIN. There is no public address.";
  }
  const passNote = $("passphrase-note");
  if (passNote) {
    passNote.textContent = phoneReach
      ? "Send this separately. The QR and link carry the token, not the passphrase."
      : "Send this separately. Paste the token into the other Bula under Receive. It is not in the token. There is no public address.";
  }
  const tokenNote = $("token-note");
  if (tokenNote) {
    tokenNote.textContent = phoneReach
      ? "Paste it in Bula under Receive, or carry it over as a file. It needs the passphrase to open anything."
      : "Paste it into the other Bula under Receive, or carry it over as a file. It needs the passphrase. There is no public address.";
  }
  $("address").textContent = next.address;
  $("token").textContent = next.token;
  $("passphrase").textContent = next.passphrase;
  $("words").replaceChildren(...next.words.split("-").map((word) => {
    const item = document.createElement("li");
    item.textContent = word;
    return item;
  }));
  $("live-error").hidden = true;
  inbox = next.chat || emptyInbox();
  renderState();
  setScreen("send", "live");
  $("live-title").focus();
  clearInterval(refreshing);
  refreshing = setInterval(refresh, refreshEvery);
  followChat(inbox.rev);
}

async function refresh() {
  const next = await call("Current");
  if (!next || !session) return;
  const { chat: _a, ...now } = next;
  const { chat: _b, ...was } = session;
  if (JSON.stringify(now) === JSON.stringify(was)) {
    session = next;
    return;
  }
  session = next;
  renderState();
}

function renderState() {
  const { files, devices, locked, pin } = session;
  $("live-title").textContent = files.length ? "Sharing " + countFiles(files) : "No files yet";
  $("live-size").textContent = files.length ? totalSize(files) + " in total" : "People can already connect.";
  $("empty").hidden = files.length > 0;
  $("live-files").replaceChildren(...files.map(sharedRow));
  $("pin").textContent = pin.slice(0, 3) + " " + pin.slice(3);
  $("locked").hidden = !locked;
  $("connected").classList.toggle("is-on", devices.length > 0);
  $("connected").textContent = devices.length === 0 ? "No devices connected"
    : devices.length === 1 ? "1 device connected" : devices.length + " devices connected";
  $("devices-panel").hidden = devices.length === 0;
  $("devices").replaceChildren(...devices.map((device) => deviceRow(device, (id) => {
    change("Couldn't disconnect that device.", () => call("DisconnectDevice", id));
  })));
  paintShareConnection($("host-connection"), session.connection, devices);
  renderChat();
}

function renderChat() {
  const devices = session?.devices || [];
  if (!devices.some((device) => device.id === chatPeer)) chatPeer = devices[0]?.id || "";
  const peers = $("host-chat-peers");
  peers.hidden = devices.length < 2;
  peers.replaceChildren(...devices.map(peerChip));
  const empty = $("host-chat-empty");
  const form = $("host-chat-form");
  const hint = $("host-chat-hint");
  if (!chatPeer) {
    empty.hidden = false;
    empty.textContent = "Chat starts when someone connects. Each person has a private thread with you.";
    $("host-chat").hidden = true;
    $("host-chat").replaceChildren();
    form.hidden = true;
    hint.textContent = "Each connected person has a private thread with you.";
    return;
  }
  form.hidden = false;
  const log = threadFor(inbox, chatPeer);
  paintChat("host-chat", log);
  if (!log.msgs?.length) {
    empty.hidden = false;
    empty.textContent = "No messages yet with " + chatPeer + ".";
  }
  chatRead.set(chatPeer, log.rev || 0);
  hint.textContent = devices.length === 1 ? "Private with " + chatPeer + "." : "Private with the selected device.";
}

function peerChip(device) {
  const btn = document.createElement("button");
  btn.type = "button";
  btn.textContent = device.id;
  btn.setAttribute("aria-pressed", String(device.id === chatPeer));
  const log = threadFor(inbox, device.id);
  if (device.id !== chatPeer && (log.rev || 0) > (chatRead.get(device.id) || 0) && log.msgs?.length) {
    btn.classList.add("is-new");
  }
  btn.addEventListener("click", () => {
    chatPeer = device.id;
    renderChat();
  });
  return btn;
}

async function followChat(rev) {
  const run = {};
  chatting = run;
  while (chatting === run) {
    try {
      const next = await call("WaitChat", rev);
      if (chatting !== run) return;
      inbox = next || emptyInbox();
      rev = inbox.rev;
      renderChat();
    } catch {
      if (chatting !== run) return;
      await new Promise((done) => setTimeout(done, refreshEvery));
    }
  }
}

function sharedRow(file) {
  const { row } = fileRow(file);
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "btn btn-bare btn-icon";
  btn.title = "Remove";
  btn.append(icon("close"));
  btn.setAttribute("aria-label", "Remove " + file.name);
  btn.addEventListener("click", () => change("Couldn't remove it.", () => call("RemoveFile", file.id)));
  row.append(btn);
  return row;
}

async function stopShare() {
  chatting = null;
  chatPeer = "";
  inbox = emptyInbox();
  chatRead.clear();
  clearInterval(refreshing);
  await call("StopShare");
  session = null;
  setScreen("send", "idle");
}

// flash shows a result in the button that caused it.
function flash(btn, text) {
  const label = btn.querySelector("span");
  if (btn.classList.contains("is-done")) return;
  const before = label.textContent;
  btn.classList.add("is-done");
  label.textContent = text;
  setTimeout(() => {
    btn.classList.remove("is-done");
    label.textContent = before;
  }, 1500);
}

async function copy(btn) {
  try {
    await Clipboard.SetText(session[btn.dataset.copy]);
    flash(btn, "Copied");
  } catch {
    flash(btn, "Couldn't copy");
  }
}

async function saveToken() {
  if (await call("SaveToken")) flash($("save-token"), "Saved");
}

startBtn.addEventListener("click", startShare);
$("pick-files").addEventListener("click", () => pickWith("PickFiles"));
$("pick-folder").addEventListener("click", () => pickWith("PickFolder"));
$("clear-picked").addEventListener("click", () => {
  picked = [];
  renderPicked();
});
$("add-files").addEventListener("click", () => pickAndAdd("PickFiles"));
$("add-folder").addEventListener("click", () => pickAndAdd("PickFolder"));
$("new-pin").addEventListener("click", () => change("Couldn't make a new PIN.", () => call("NewPIN")));
$("save-token").addEventListener("click", () => change("Couldn't save the token.", saveToken));
$("stop").addEventListener("click", stopShare);
$("tab-send").addEventListener("click", () => openTab("send"));
document.querySelectorAll("[data-copy]").forEach((btn) => btn.addEventListener("click", () => copy(btn)));

bindChat({ form: "host-chat-form", input: "host-chat-input", error: "host-chat-error" }, async (text) => {
  if (!chatPeer) throw new Error("Nobody is connected.");
  try {
    await call("Say", text, chatPeer);
  } catch (err) {
    throw new Error("Couldn't send that message. " + errorText(err));
  }
});

Events.On("bula:files-dropped", (event) => {
  if (!event.data?.length) return;
  if (isShown("live")) addFiles(event.data);
  else if (isShown("idle") && !startBtn.disabled) pick(event.data);
});

renderPicked();
bindSettings();
call("Instance").then((id) => { $("instance").textContent = id; });
// The share outlives a page reload, so pick it back up.
call("Current").then((current) => current && showLive(current));
