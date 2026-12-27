import { bindChat, paintChat } from "./chat.js";
import { deriveKeys, openSealed, pinProof, requestMac, sealBytes } from "./decrypt.js";
import { createDownloads } from "./downloads.js";
import { connectedFor, paintConnection, paintSenderIdentity } from "./format.js";
import { BadSecret, isToken, secretIn, showCodeField, splitWords, tokenPhrase, wordCount } from "./signin.js";

const $ = (id) => document.getElementById(id);
const gate = $("gate");
const secretInput = $("secret");
const codeInput = $("code");
const unlockBtn = $("unlock-btn");

// Kept in this tab only. Leaving the secret in the address would put it in the
// browser history, which many people sync. phrase is set once a sign-in worked,
// so a reload can decrypt again without asking.
const store = {
  get secret() { return sessionStorage.getItem("secret") || ""; },
  set secret(value) { sessionStorage.setItem("secret", value); },
  get phrase() { return sessionStorage.getItem("phrase") || ""; },
  set phrase(value) { sessionStorage.setItem("phrase", value); },
  get salt() { return sessionStorage.getItem("salt") || ""; },
  set salt(value) { sessionStorage.setItem("salt", value); },
  get session() { return sessionStorage.getItem("session") || ""; },
  set session(value) { sessionStorage.setItem("session", value); },
  get seq() { return Number(sessionStorage.getItem("seq") || "0"); },
  set seq(value) { sessionStorage.setItem("seq", String(value)); },
};

class SessionEnded extends Error {}

const pollLimit = 40_000;
const retryDelay = 3000;

let usesToken = false;
let shareKey = null;
let wordList = null;
let polling = null;

const downloads = createDownloads(async (file, onDone) => {
  const res = await get("/files/" + file.id);
  let done = 0;
  save(file, await openSealed(res.body, shareKey, file.id, (n) => onDone(done += n)));
});

async function signedFetch(path, opts = {}) {
  if (!store.session || !store.phrase || !store.salt) throw new SessionEnded();
  const url = new URL(path, location.origin);
  const method = opts.method || "GET";
  const body = opts.body;
  const next = store.seq + 1;
  const mac = await requestMac(
    store.phrase,
    store.salt,
    store.session,
    next,
    method,
    url.pathname,
    url.searchParams.toString() ? `${url.searchParams}` : url.search.slice(1),
    body,
  );
  const headers = {
    ...opts.headers,
    [ "X-Bula-Session" ]: store.session,
    [ "X-Bula-Seq" ]: String(next),
    [ "X-Bula-Mac" ]: mac,
  };
  const res = await fetch(path, { ...opts, method, headers, body });
  if (res.status === 401) {
    endSession();
    throw new SessionEnded();
  }
  if (!res.ok) throw new Error(path + " failed");
  store.seq = next;
  return res;
}

async function get(path, signal) {
  return signedFetch(path, { signal });
}

async function fetchSealed(path, item, signal) {
  const res = await get(path, signal);
  return JSON.parse(await (await openSealed(res.body, shareKey, item)).text());
}

function fetchList(after, signal) {
  return fetchSealed("/files?after=" + after, "list", signal);
}

function save(file, blob) {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = file.name.split("/").pop();
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
}

function showPeople(info) {
  if (info.id) $("device").textContent = info.id;
  const mineMeta = $("device-meta");
  if (mineMeta && (info.addr || info.since)) {
    const parts = [];
    if (info.addr) parts.push(info.addr);
    const ago = connectedFor(info.since);
    if (ago) parts.push(ago);
    mineMeta.textContent = parts.join(" · ");
  }
  paintSenderIdentity("sender", "sender-identity", "sender-fp", info);
}

async function openSheet() {
  const [list, device, chat] = await Promise.all([
    fetchList(0),
    fetchSealed("/device", "device"),
    fetchSealed("/chat?after=0", "chat"),
  ]);
  showPeople(device);
  showPeople(list);
  paintChat("web-chat", chat || { msgs: [] });
  try {
    paintConnection($("connection"), await (await get("/connection")).json());
  } catch {
    paintConnection($("connection"), null);
  }
  codeInput.value = "";
  downloads.update(list.files);
  gate.hidden = true;
  $("sheet").hidden = false;
  $("files-title").focus();
  follow(list.rev);
  followChat(chat?.rev || 0);
}

let chatting = null;

async function followChat(rev) {
  const run = { wake() {} };
  chatting = run;
  while (chatting === run) {
    const abort = new AbortController();
    const timer = setTimeout(() => abort.abort(), pollLimit);
    run.wake = () => abort.abort();
    try {
      const log = await fetchSealed("/chat?after=" + rev, "chat", abort.signal);
      if (chatting !== run) return;
      paintChat("web-chat", log);
      rev = log.rev || 0;
    } catch {
      if (chatting !== run) return;
      await new Promise((done) => {
        run.wake = done;
        setTimeout(done, retryDelay);
      });
    } finally {
      clearTimeout(timer);
    }
  }
}

async function sayChat(text) {
  const body = await sealBytes(new TextEncoder().encode(JSON.stringify({ text })), shareKey, "chat-in");
  const res = await signedFetch("/chat", { method: "POST", body });
  if (res.status === 401) {
    endSession();
    throw new SessionEnded();
  }
  if (!res.ok) throw new Error("Couldn't send that message.");
  return JSON.parse(await (await openSealed(res.body, shareKey, "chat")).text());
}

// follow asks for the next change over and over. The server holds each request
// until something changes.
async function follow(rev) {
  const run = { wake() {} };
  polling = run;
  while (polling === run) {
    const abort = new AbortController();
    const timer = setTimeout(() => abort.abort(), pollLimit);
    run.wake = () => abort.abort();
    try {
      const list = await fetchList(rev, abort.signal);
      if (polling !== run) return;
      rev = list.rev;
      showPeople(list);
      downloads.update(list.files);
      $("offline").hidden = true;
    } catch {
      if (polling !== run) return;
      if (!run.woken) {
        $("offline").hidden = false;
        await new Promise((done) => {
          run.wake = done;
          setTimeout(done, retryDelay);
        });
      }
      run.woken = false;
    } finally {
      clearTimeout(timer);
    }
  }
}

// A phone freezes a page in the background, which can leave a dead request.
document.addEventListener("visibilitychange", () => {
  if (document.hidden || !polling) return;
  polling.woken = true;
  polling.wake();
});

function endSession() {
  if ($("sheet").hidden) return;
  polling = null;
  chatting = null;
  downloads.reset();
  $("sheet").hidden = true;
  showGate();
  $("unlock-error").textContent = "You were signed off. Sign in again to continue.";
}

// signOff also forgets the words or the token. The reload stops downloads and
// drops the keys from memory.
async function signOff() {
  polling = null;
  chatting = null;
  $("sign-off").disabled = true;
  try {
    await signedFetch("/signoff", { method: "POST" });
  } catch {
    // Without a connection the session runs out by itself.
  }
  sessionStorage.clear();
  sessionStorage.setItem("signedOff", "yes");
  location.reload();
}

// setOpen empties the keyway of the mark once the share is unlocked.
function setOpen(open) {
  $("gate-mark").src = open ? "/shared/mark-plate-open.svg" : "/shared/mark-plate.svg";
  $("gate-state").textContent = open ? "Open" : "Sealed";
}

function showGate() {
  setOpen(false);
  gate.hidden = false;
  $("unlock-form").hidden = false;
  showCodeField($("code-label"), codeInput, usesToken);
  $("secret-label").textContent = usesToken ? "Token" : "Six words";
  secretInput.placeholder = usesToken ? "Starts with bula1-" : "In order, with spaces";
  askSecret(!store.secret);
}

function askSecret(needed) {
  const code = usesToken ? "passphrase" : "PIN";
  $("secret-field").hidden = !needed;
  $("gate-lede").textContent = needed
    ? `Enter the ${usesToken ? "token" : "words"} and the ${code} from the sender.`
    : `Enter the ${code} from the sender.`;
  (needed ? secretInput : codeInput).focus();
}

async function checkWords(words) {
  wordList ??= fetch("/words.txt").then((res) => res.text()).then((all) => new Set(all.split("\n")));
  const known = await wordList;
  const typo = words.find((word) => !known.has(word));
  if (typo) throw new BadSecret(`"${typo}" is not a word that shares use. Check its spelling.`);
  if (words.length !== wordCount) throw new BadSecret(`Enter all ${wordCount} words. You have ${words.length}.`);
}

const statusText = {
  401: "That PIN is wrong. Check it with the sender.",
  423: "Too many wrong PINs. Ask the sender for a new one.",
};

// readEntry turns what was typed into the phrase for the keys, and the PIN.
async function readEntry(secret) {
  if (usesToken) return { phrase: tokenPhrase(secret, codeInput.value) };
  const words = splitWords(secret);
  await checkWords(words);
  const pin = codeInput.value.replace(/\D/g, "");
  if (pin.length !== 6) throw new BadSecret("The PIN has 6 digits.");
  return { phrase: words.join("-"), pin };
}

async function hello() {
  const res = await fetch("/hello");
  if (!res.ok) throw new Error("/hello failed");
  return res.json();
}

async function unlock() {
  const typed = secretInput.value;
  const secret = $("secret-field").hidden ? store.secret : usesToken ? secretIn(typed) : secretIn(typed) || typed;
  const { phrase, pin } = await readEntry(secret);
  const banner = await hello();
  const keys = await deriveKeys(phrase, banner.salt);
  const body = { proof: keys.proof };
  if (usesToken) {
    /* token shares send proof only */
  } else {
    body.nonce = banner.nonce;
    body.pinProof = await pinProof(phrase, pin, banner.salt, banner.nonce);
  }
  const res = await fetch("/unlock", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (res.status === 403 && usesToken) {
    codeInput.select();
    throw new BadSecret("That passphrase doesn't fit this token. Check it with the sender.");
  }
  if (res.status === 403) {
    secretInput.value = splitWords(secret).join(" ");
    askSecret(true);
    throw new BadSecret("Those words don't match this share. Check them with the sender.");
  }
  if (!res.ok) {
    codeInput.select();
    throw new BadSecret(statusText[res.status] || "The share didn't respond properly. Ask the sender if it's still running.");
  }
  const joined = await res.json();
  shareKey = keys.shareKey;
  store.secret = secret;
  store.phrase = phrase;
  store.salt = banner.salt;
  store.session = joined.session;
  store.seq = 0;
  setOpen(true);
  await openSheet();
}

$("unlock-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  if (unlockBtn.disabled) return;
  unlockBtn.disabled = true;
  unlockBtn.classList.add("is-busy");
  unlockBtn.textContent = "Opening…";
  $("unlock-error").textContent = "";
  try {
    await unlock();
  } catch (err) {
    setOpen(false);
    $("unlock-error").textContent = err instanceof BadSecret
      ? err.message
      : "Can't reach the share. Ask the sender if it's still running.";
  } finally {
    unlockBtn.disabled = false;
    unlockBtn.classList.remove("is-busy");
    unlockBtn.textContent = "Open files";
  }
});

async function start() {
  if (sessionStorage.getItem("signedOff")) {
    sessionStorage.removeItem("signedOff");
    $("gate-title").textContent = "You signed off";
  }
  const linked = decodeURIComponent(location.hash.slice(1));
  if (linked) {
    if (linked !== store.secret) store.phrase = "";
    store.secret = linked;
    history.replaceState(null, "", location.pathname);
  }
  if (!crypto.subtle) {
    $("gate-lede").textContent = "This browser can't decrypt files here. Open the address in an up-to-date browser.";
    return;
  }
  let share;
  try {
    share = await hello();
  } catch {
    $("gate-lede").textContent = "Can't reach the share. Check that the sender is still sharing, then reload this page.";
    return;
  }
  usesToken = share.mode === "token-handoff";
  if (isToken(store.secret) !== usesToken) store.secret = "";
  if (await resume(share.salt)) return;
  showGate();
}

// resume opens the files without a PIN when this browser is still signed in, for
// example after a reload, or when the link is opened again. The PIN may have
// changed since then.
async function resume(salt) {
  const phrase = store.phrase || (usesToken ? "" : splitWords(store.secret).join("-"));
  if (!phrase) return false;
  try {
    if (!store.session) return false;
    shareKey = (await deriveKeys(phrase, salt)).shareKey;
    store.salt = salt;
    if (!(await get("/device")).ok) return false;
    await openSheet();
    store.phrase = phrase;
    return true;
  } catch {
    return false;
  }
}

// Opening the same link again must not interrupt downloads.
function followLink() {
  if ($("sheet").hidden || decodeURIComponent(location.hash.slice(1)) !== store.secret) {
    location.reload();
    return;
  }
  history.replaceState(null, "", location.pathname);
}

bindChat({ form: "web-chat-form", input: "web-chat-input", error: "web-chat-error" }, async (text) => {
  paintChat("web-chat", await sayChat(text));
});

$("sign-off").addEventListener("click", signOff);
addEventListener("hashchange", followLink);
start();
