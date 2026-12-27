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

const learnMore = "https://github.com/agSant01/bula/blob/main/docs/security.md#pqc-secure-and-cnsa-20";

const fieldHelp = {
  Profile: "Which security rules this hop uses. browser-hybrid is the website path so phones and browsers can download. p2p-cnsa2 is Bula talking to Bula with the stronger native settings.",
  TLS: "The encrypted-connection version. Bula only accepts TLS 1.3.",
  Cipher: "How the bytes are locked after the handshake. Bula uses AES-256.",
  Negotiated: "The key-agreement method this hop actually used. This is separate from the certificate.",
  "Server preferred": "The key-agreement methods this share offered, strongest first.",
  "Took preferred": "Whether this client used the first method the server offered. A browser that cannot do ML-KEM-1024 may take a later hybrid instead.",
  "PQC Secure": "This connection uses a post-quantum-safe key agreement, such as X25519MLKEM768, so recorded traffic is much harder to decrypt later with a quantum computer. Same idea as Cloudflare’s browser PQ check: it looks at key agreement only. It does not mean every algorithm is NSA CNSA 2.0.",
  "CNSA 2.0": "NSA’s full CNSA 2.0 suite for National Security Systems: specific sizes such as ML-KEM-1024, ML-DSA-87, AES-256-GCM, and SHA-384. A hop can be PQC Secure on key exchange and still not CNSA 2.0 if it uses ML-KEM-768, a classical P-384 certificate, AES-128 on QUIC Initial, or TLS that ends at Cloudflare with other choices.",
  Algorithm: "How the certificate is signed. The website path uses P-384 ECDSA. Native Bula uses ML-DSA-87. This is separate from key agreement.",
  Name: "The name written on the certificate this hop presented.",
  Fingerprint: "A SHA-384 hash of the certificate public key. Native Bula uses this as the identity pin. It is not a login.",
  "Post-quantum signature": "Yes when the certificate is signed with ML-DSA-87. A P-384 ECDSA certificate is classical, even if key agreement is PQC Secure.",
  "Terminating TLS": "The named provider decrypts HTTPS at their edge, then reconnects to this computer. They can see the PIN and paths. Files stay encrypted. That hop is not CNSA 2.0.",
  "QUIC Initial": "A direct fallback over QUIC. Opening packets use AES-128, so this hop is not CNSA 2.0. TLS 1.3 over TCP is the CNSA-shaped path.",
  Note: "Extra context for this hop, such as a client that did not take the preferred key-agreement method.",
  "This share": "What the website path offers, including the origin certificate and whether a tunnel ends TLS. Each connected device shows the hop it actually used.",
};

function yesNo(value) {
  return value ? "yes" : "no";
}

function helpButton(label) {
  const text = fieldHelp[label];
  if (!text) return null;
  const wrap = document.createElement("span");
  wrap.className = "tls-help";
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "tls-info";
  btn.setAttribute("aria-label", "About " + label);
  btn.setAttribute("aria-expanded", "false");
  btn.append(icon("info"));
  const tip = document.createElement("span");
  tip.className = "tls-tip";
  tip.setAttribute("role", "tooltip");
  tip.hidden = true;
  tip.append(text + " ");
  const more = document.createElement("a");
  more.href = learnMore;
  more.target = "_blank";
  more.rel = "noreferrer";
  more.textContent = "Learn more";
  tip.append(more);
  const show = (on) => {
    tip.hidden = !on;
    btn.setAttribute("aria-expanded", on ? "true" : "false");
  };
  btn.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    show(tip.hidden);
  });
  btn.addEventListener("mouseenter", () => show(true));
  wrap.addEventListener("mouseleave", () => show(false));
  btn.addEventListener("focus", () => show(true));
  btn.addEventListener("blur", () => show(false));
  wrap.append(btn, tip);
  return wrap;
}

function addRow(grid, label, value) {
  if (value === "" || value == null) return;
  const dt = document.createElement("div");
  dt.className = "tls-label";
  dt.append(label);
  const help = helpButton(label);
  if (help) dt.append(help);
  const dd = document.createElement("div");
  dd.className = "tls-value";
  dd.textContent = value;
  grid.append(dt, dd);
}

function addSection(root, title, rows) {
  const heading = document.createElement("p");
  heading.className = "tls-section";
  heading.append(title);
  const help = helpButton(title);
  if (help) heading.append(help);
  const grid = document.createElement("div");
  grid.className = "tls-grid";
  for (const [label, value] of rows) addRow(grid, label, value);
  if (!grid.childElementCount) return;
  root.append(heading, grid);
}

export function paintConnection(root, info) {
  if (!root) return;
  root.replaceChildren();
  if (!info) return;
  const kexPqc = info.kexPqc ?? info.pqc;
  addSection(root, "Connection", [
    ["Profile", info.profile],
    ["TLS", info.version],
    ["Cipher", info.cipher],
  ]);
  addSection(root, "Key exchange", [
    ["Negotiated", info.kex],
    ["Server preferred", (info.preferredKex || []).join(", ")],
    ["Took preferred", info.kex ? yesNo(info.preferredTaken) : ""],
    ["PQC Secure", info.kex ? yesNo(kexPqc) : ""],
    ["CNSA 2.0", info.kex ? yesNo(info.kexCnsa) : ""],
  ]);
  addSection(root, "Certificate", [
    ["Algorithm", info.certAlgo],
    ["Name", info.certCN],
    ["Fingerprint", info.certFingerprint],
    ["Post-quantum signature", info.certAlgo ? yesNo(info.certPqc) : ""],
    ["CNSA 2.0", info.certAlgo ? yesNo(info.certCnsa) : ""],
  ]);
  const hop = [
    ["CNSA 2.0", info.version || info.kex ? yesNo(info.cnsa) : ""],
  ];
  if (info.terminating) hop.push(["Terminating TLS", info.terminatingVia || "yes"]);
  if (info.quicInitialAes128) hop.push(["QUIC Initial", "AES-128-GCM (opening packets; not CNSA 2.0)"]);
  if (info.note) hop.push(["Note", info.note]);
  addSection(root, "This hop", hop);
}

export function paintShareConnection(root, origin, devices) {
  if (!root) return;
  root.replaceChildren();
  const share = document.createElement("div");
  const title = document.createElement("p");
  title.className = "tls-section";
  title.append("This share");
  const help = helpButton("This share");
  if (help) title.append(help);
  share.append(title);
  const body = document.createElement("div");
  paintConnection(body, origin || {});
  share.append(body);
  root.append(share);
  for (const device of devices || []) {
    const heading = document.createElement("p");
    heading.className = "tls-section";
    heading.textContent = device.id;
    root.append(heading);
    const hop = document.createElement("div");
    paintConnection(hop, device.connection);
    root.append(hop);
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
