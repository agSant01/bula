const units = ["KB", "MB", "GB", "TB"];

export function formatBytes(n) {
  if (n < 1024) return n + " B";
  let value = n / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return value.toFixed(value >= 10 ? 0 : 1) + " " + units[unit];
}

export function countFiles(files) {
  return files.length + (files.length === 1 ? " file" : " files");
}

export function totalSize(files) {
  return formatBytes(files.reduce((sum, file) => sum + file.size, 0));
}

const kinds = {
  image: /\.(avif|gif|heic|jpe?g|png|svg|webp)$/i,
  video: /\.(avi|m4v|mkv|mov|mp4|webm)$/i,
  archive: /\.(7z|gz|rar|tar|tgz|zip)$/i,
  audio: /\.(aac|aiff|flac|m4a|mp3|ogg|opus|wav|wma)$/i,
  document: /\.(doc|docx|odt|pages|pdf|rtf)$/i,
  spreadsheet: /\.(csv|numbers|ods|tsv|xls|xlsx)$/i,
  presentation: /\.(key|odp|ppt|pptx)$/i,
  text: /\.(c|cc|cpp|cs|css|go|h|html?|java|js|json|jsx|kt|log|lua|md|php|py|rb|rs|sh|sql|swift|toml|ts|tsx|txt|xml|ya?ml)$/i,
};

function fileKind(file) {
  const name = file.name || "";
  if (file.dir || file.directory || file.isDir) return "folder";
  if (file.type === "directory" || file.type === "folder") return "folder";
  if (/[/\\]$/.test(name)) return "folder";
  return Object.keys(kinds).find((k) => kinds[k].test(name)) || "file";
}

export function formatFingerprint(hex) {
  if (!hex) return "";
  return hex.slice(0, 16).replace(/(.{4})/g, "$1 ").trim();
}

export function paintSenderIdentity(nameId, wrapId, fpId, info) {
  const nameEl = document.getElementById(nameId);
  if (nameEl && (info.hostName || info.host)) nameEl.textContent = info.hostName || info.host;
  const wrap = document.getElementById(wrapId);
  const fp = document.getElementById(fpId);
  const fingerprint = info.hostFingerprint || info.connection?.certFingerprint || "";
  if (!fingerprint) return;
  if (fp) {
    fp.textContent = formatFingerprint(fingerprint) + " · SHA-384";
    fp.title = fingerprint;
  }
  if (wrap) wrap.hidden = false;
}

export function connectedFor(since) {
  if (!since) return "";
  const sec = Math.max(0, Math.floor(Date.now() / 1000 - since));
  if (sec < 45) return "just now";
  if (sec < 3600) return Math.floor(sec / 60) + " min";
  if (sec < 86400) return Math.floor(sec / 3600) + " h";
  return Math.floor(sec / 86400) + " d";
}

export function deviceRow(device, onKick) {
  const item = document.createElement("li");
  const id = document.createElement("code");
  id.textContent = device.id;
  const meta = document.createElement("span");
  meta.className = "soft small";
  const parts = [];
  if (device.name && device.name !== device.id) parts.push(device.name);
  if (device.fingerprint) parts.push(formatFingerprint(device.fingerprint));
  if (device.addr) parts.push(device.addr);
  const ago = connectedFor(device.since);
  if (ago) parts.push(ago);
  meta.textContent = parts.join(" · ");
  if (device.fingerprint) {
    id.title = device.fingerprint;
    meta.title = device.fingerprint;
  }
  const who = document.createElement("div");
  who.append(id, meta);
  item.append(who);
  if (onKick) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "btn btn-bare btn-icon";
    btn.title = "Disconnect";
    btn.setAttribute("aria-label", "Disconnect " + device.id);
    btn.append(icon("sign-off"));
    btn.addEventListener("click", () => onKick(device.id));
    item.append(btn);
  }
  return item;
}

export function icon(name) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("class", "icon");
  svg.setAttribute("aria-hidden", "true");
  const use = document.createElementNS("http://www.w3.org/2000/svg", "use");
  use.setAttribute("href", "/shared/sprite.svg#" + name);
  svg.append(use);
  return svg;
}

export function setButton(btn, iconName, text) {
  btn.replaceChildren(icon(iconName), text);
}

export function paintConnection(root, info) {
  if (!root) return;
  root.replaceChildren();
  if (!info) return;
  const rows = [
    ["Profile", info.profile],
    ["TLS", info.version],
    ["Cipher", info.cipher],
    ["Key exchange", info.kex],
    ["Server preferred", (info.preferredKex || []).join(", ")],
    ["Took preferred", info.preferredTaken === false ? "no" : info.preferredTaken ? "yes" : ""],
    ["Certificate", [info.certAlgo, info.certCN].filter(Boolean).join(" · ")],
    ["Fingerprint", info.certFingerprint],
    ["CNSA 2.0", info.cnsa ? "yes" : "no"],
    ["PQC", info.pqc ? "yes" : "no"],
  ];
  if (info.terminating) rows.push(["Terminating TLS", info.terminatingVia || "yes"]);
  if (info.quicInitialAes128) rows.push(["QUIC Initial", "AES-128-GCM (RFC 9001, not CNSA)"]);
  if (info.note) rows.push(["Note", info.note]);
  if (info.preferredTaken === false && info.preferredKex?.[0] && info.kex) {
    rows.push(["Negotiated vs preferred", `this client took ${info.kex}; server preferred ${info.preferredKex[0]}`]);
  }
  for (const [label, value] of rows) {
    if (!value) continue;
    const dt = document.createElement("dt");
    dt.textContent = label;
    const dd = document.createElement("dd");
    dd.textContent = value;
    root.append(dt, dd);
  }
}

// fileRow builds the icon, name, and size part of a row, shared by both pages.
export function fileRow(file) {
  const cut = file.name.lastIndexOf("/") + 1;
  const row = document.createElement("li");
  row.className = "file";
  const text = document.createElement("div");
  const name = document.createElement("p");
  name.className = "file-name";
  if (cut) {
    const dir = document.createElement("span");
    dir.className = "file-dir";
    dir.textContent = file.name.slice(0, cut);
    name.append(dir);
  }
  name.append(file.name.slice(cut));
  const note = document.createElement("p");
  note.className = "file-note";
  note.textContent = formatBytes(file.size);
  text.append(name, note);
  row.append(icon(fileKind(file)), text);
  return { row, note };
}
