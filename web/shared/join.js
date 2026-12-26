import { Call, Events } from "/wails/runtime.js";
import { bindChat, paintChat } from "./chat.js";
import { createDownloads } from "./downloads.js";
import { connectedFor, paintConnection, paintSenderIdentity } from "./format.js";
import { openTab, setScreen } from "./screens.js";
import { isToken, secretIn, showCodeField } from "./signin.js";

const $ = (id) => document.getElementById(id);
const place = $("join-place");
const joinError = $("join-error");
const autoSave = $("auto-save");
const call = (method, ...args) => Call.ByName("github.com/gsantiago/bulla/internal/ui.ReceiveService." + method, ...args);

const retryDelay = 3000;
const progress = new Map();

let folder = localStorage.getItem("folder") || "";
let following = null;

const downloads = createDownloads(async (file, onDone) => {
  progress.set(file.id, onDone);
  try {
    return "Saved as " + await call("Save", file, folder);
  } finally {
    progress.delete(file.id);
  }
});

// A token or a link already carries part of what the sender shows.
function showFields() {
  const secret = secretIn(place.value);
  $("join-words-field").hidden = secret !== "";
  showCodeField($("join-code-label"), $("join-code"), isToken(secret));
}

async function openToken() {
  joinError.textContent = "";
  try {
    const token = await call("OpenToken");
    if (!token) return;
    place.value = token;
    showFields();
    $("join-code").focus();
  } catch (err) {
    joinError.textContent = sentence(err);
  }
}

function sentence(err) {
  const text = String(err?.message || err);
  return text.charAt(0).toUpperCase() + text.slice(1) + ".";
}

async function connect() {
  await call("Connect", place.value, $("join-words").value, $("join-code").value);
  const view = await call("Wait", 0);
  $("join-form").reset();
  showFields();
  downloads.reset();
  setScreen("receive", "sheet");
  $("files-title").focus();
  update(view);
  follow(view.list.rev);
  followChat(0);
}

function showPeople(info) {
  if (info.id) $("device").textContent = info.id;
  const mineMeta = $("join-device-meta");
  if (mineMeta && (info.addr || info.since)) {
    const parts = [];
    if (info.addr) parts.push(info.addr);
    const ago = connectedFor(info.since);
    if (ago) parts.push(ago);
    mineMeta.textContent = parts.join(" · ");
  }
  paintSenderIdentity("join-sender", "join-sender-identity", "join-sender-fp", info);
}

function update(view) {
  const added = downloads.update(view.list.files);
  showPeople({
    id: view.device,
    host: view.host || view.list.host,
    hostName: view.hostName,
    hostFingerprint: view.hostFingerprint,
    addr: view.addr,
    since: view.since,
    connection: view.connection,
  });
  const hop = view.connection || {};
  $("route").textContent = view.direct
    ? hop.cnsa
      ? "Connected directly over TLS 1.3 (CNSA-shaped). No QUIC Initial."
      : hop.quicInitialAes128
        ? "Connected directly over QUIC. 1-RTT is AES-256; QUIC Initial is AES-128 (RFC 9001), so this hop is not CNSA 2.0."
        : "Connected directly to the other computer."
    : hop.terminating
      ? `Connected through ${hop.terminatingVia || "a tunnel"} that terminates TLS (not passthrough, not CNSA 2.0). Files stay encrypted.`
      : "Connected through the web address. Files stay encrypted on the way.";
  paintConnection($("join-connection"), hop);
  if (autoSave.checked) saveAll(added);
}

async function saveAll(files) {
  for (const file of files) await downloads.download(file.id);
}

let chatting = null;

async function followChat(rev) {
  const run = {};
  chatting = run;
  while (chatting === run) {
    try {
      const log = await call("WaitChat", rev);
      if (chatting !== run) return;
      paintChat("join-chat", log);
      rev = log.rev || 0;
    } catch {
      if (chatting !== run) return;
      await new Promise((done) => setTimeout(done, retryDelay));
    }
  }
}

async function follow(rev) {
  const run = {};
  following = run;
  while (following === run) {
    try {
      const view = await call("Wait", rev);
      if (following !== run) return;
      if (view.signedOut) {
        leave("You were signed off. Connect again.");
        return;
      }
      rev = view.list.rev;
      update(view);
      $("offline").hidden = true;
    } catch {
      if (following !== run) return;
      $("offline").hidden = false;
      await new Promise((done) => setTimeout(done, retryDelay));
    }
  }
}

function leave(message) {
  following = null;
  chatting = null;
  call("Disconnect");
  $("offline").hidden = true;
  setScreen("receive", "join");
  joinError.textContent = message;
}

function setFolder(path) {
  folder = path;
  $("folder").textContent = path;
}

$("join-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const btn = $("join-btn");
  if (btn.disabled) return;
  btn.disabled = true;
  btn.classList.add("is-busy");
  btn.textContent = "Connecting…";
  joinError.textContent = "";
  try {
    await connect();
  } catch (err) {
    joinError.textContent = sentence(err);
  } finally {
    btn.disabled = false;
    btn.classList.remove("is-busy");
    btn.textContent = "Connect";
  }
});

$("tab-receive").addEventListener("click", () => {
  openTab("receive");
  place.focus();
});
place.addEventListener("input", showFields);
$("open-token").addEventListener("click", openToken);
$("sign-off").addEventListener("click", () => leave(""));
$("pick-out").addEventListener("click", async () => {
  const picked = await call("PickFolder");
  if (!picked) return;
  setFolder(picked);
  localStorage.setItem("folder", picked);
});

autoSave.checked = localStorage.getItem("autoSave") === "true";
autoSave.addEventListener("change", () => localStorage.setItem("autoSave", autoSave.checked));

Events.On("bulla:progress", (event) => progress.get(event.data.id)?.(event.data.done));

bindChat({ form: "join-chat-form", input: "join-chat-input", error: "join-chat-error" }, (text) => call("Say", text));

if (folder) setFolder(folder);
else call("DefaultFolder").then(setFolder);
showFields();
