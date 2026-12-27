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

const learnMore = "/shared/security.html#pqc-secure-and-cnsa-20";

const fieldHelp = {
  "Security at a glance": "Green means yes, red means no. PQ key is post-quantum key agreement (like Cloudflare’s browser PQ check). CNSA key and CNSA hop are the full NSA CNSA 2.0 suite. PQ sign is an ML-DSA certificate. A hop can have a green PQ key and a red CNSA hop.",
  Path: "Browser path is for phones and the join page. Bula direct is native Bula-to-Bula with stronger settings.",
  TLS: "The encrypted-connection version. Bula only accepts TLS 1.3.",
  Cipher: "How the bytes are locked after the handshake. Bula uses AES-256.",
  Negotiated: "The key-agreement method this hop actually used. This is separate from the certificate.",
  "Server preferred": "The key-agreement methods this share offered, strongest first.",
  "Took preferred": "Green if this client used the server’s first choice. Red if it fell back to another group.",
  Algorithm: "How the certificate is signed. The website path uses P-384 ECDSA. Native Bula uses ML-DSA-87.",
  Name: "The name written on the certificate this hop presented.",
  Fingerprint: "A SHA-384 hash of the certificate public key. Native Bula uses this as the identity pin. It is not a login.",
  "Terminating TLS": "The named provider decrypts HTTPS at their edge, then reconnects to this computer. They can see paths, proof, pinProof, and timing—not the PIN digits. Files stay encrypted.",
  "QUIC Initial": "A direct fallback over QUIC. Opening packets use AES-128, so this hop is not CNSA 2.0. TLS 1.3 over TCP is the CNSA-shaped path.",
  Note: "Extra context for this hop, such as a client that did not take the preferred key-agreement method.",
  "This share": "What the website path offers, including the origin certificate and whether a tunnel ends TLS. Each connected device shows the hop it actually used.",
  "File encryption":
    "Bula seals file names and contents with AES-256-GCM using keys from the join secret. This is separate from TLS. Without the words or token, intermediaries see ciphertext only. It is not full end-to-end TLS when a tunnel terminates HTTPS—they can still see paths, proof, pinProof, and timing, and could swap the web page. The PIN digits are not sent.",
};

function securityDot(yes) {
  const dot = document.createElement("span");
  dot.className = "tls-dot " + (yes ? "is-yes" : "is-no");
  return dot;
}

function securityBadge(yes, label) {
  const wrap = document.createElement("span");
  wrap.className = "tls-badge";
  wrap.append(securityDot(yes), label);
  const state = document.createElement("span");
  state.className = "sr-only";
  state.textContent = yes ? ", yes" : ", no";
  wrap.append(state);
  return wrap;
}

function profileView(profile) {
  if (profile === "p2p-cnsa2") return { label: "Bula direct", icon: "splice" };
  if (profile === "browser-hybrid") return { label: "Browser path", icon: "phone" };
  return { label: profile || "", icon: "wifi" };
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
  let pinned = false;
  const show = (on) => {
    tip.hidden = !on;
    btn.setAttribute("aria-expanded", on ? "true" : "false");
  };
  const setPinned = (on) => {
    pinned = on;
    show(on);
  };
  btn.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    setPinned(tip.hidden);
  });
  btn.addEventListener("mouseenter", () => {
    if (!pinned) show(true);
  });
  wrap.addEventListener("mouseleave", () => {
    if (!pinned) show(false);
  });
  tip.addEventListener("mouseenter", () => show(true));
  tip.addEventListener("mouseleave", () => {
    if (!pinned) show(false);
  });
  more.addEventListener("click", (event) => {
    event.stopPropagation();
  });
  document.addEventListener(
    "click",
    (event) => {
      if (!wrap.contains(event.target)) setPinned(false);
    },
    true,
  );
  wrap.append(btn, tip);
  return wrap;
}

function addRow(grid, label, value, opts = {}) {
  if (opts.bool === undefined && (value === "" || value == null)) return;
  const dt = document.createElement("div");
  dt.className = "tls-label";
  dt.append(label);
  const help = helpButton(label);
  if (help) dt.append(help);
  const dd = document.createElement("div");
  dd.className = "tls-value";
  if (opts.mono) dd.classList.add("is-mono");
  if (opts.warn) dd.classList.add("is-warn");
  if (opts.bool !== undefined) {
    dd.append(securityDot(opts.bool));
    if (opts.hint) {
      const hint = document.createElement("span");
      hint.className = "tls-hint";
      hint.textContent = opts.hint;
      dd.append(hint);
    }
  } else if (opts.profile) {
    const row = document.createElement("span");
    row.className = "tls-profile";
    row.append(icon(opts.profile.icon), opts.profile.label);
    dd.append(row);
  } else if (opts.warn) {
    dd.append(icon("alert"), value);
  } else {
    dd.textContent = value;
  }
  grid.append(dt, dd);
}

function addSection(root, title, iconName, rows) {
  const grid = document.createElement("div");
  grid.className = "tls-grid";
  for (const row of rows) addRow(grid, ...row);
  if (!grid.childElementCount) return;
  const heading = document.createElement("p");
  heading.className = "tls-section";
  if (iconName) heading.append(icon(iconName));
  heading.append(title);
  root.append(heading, grid);
}

function paintSecuritySummary(root, info) {
  const kexPqc = info.kexPqc ?? info.pqc;
  const hasKex = !!info.kex;
  const hasCert = !!info.certAlgo;
  const hasHop = !!(info.version || info.kex);
  if (!hasKex && !hasCert && !hasHop) return;

  const bar = document.createElement("div");
  bar.className = "tls-summary";
  bar.append(Object.assign(document.createElement("span"), {
    className: "tls-summary-label soft",
    textContent: "At a glance",
  }));
  const badges = document.createElement("div");
  badges.className = "tls-badges";
  if (hasKex) {
    badges.append(securityBadge(kexPqc, "PQ key"), securityBadge(!!info.kexCnsa, "CNSA key"));
  }
  if (hasCert) badges.append(securityBadge(!!info.certPqc, "PQ sign"));
  if (hasHop) badges.append(securityBadge(!!info.cnsa, "CNSA hop"));
  const help = helpButton("Security at a glance");
  if (help) bar.append(help);
  bar.append(badges);
  root.append(bar);
}

function paintFileEncryptionNote(root, info) {
  const box = document.createElement("div");
  box.className = "tls-files-note";
  const head = document.createElement("p");
  head.className = "tls-files-title";
  head.append(icon("shield"), "Your files");
  const help = helpButton("File encryption");
  if (help) head.append(help);
  const body = document.createElement("p");
  body.className = "tls-files-text";
  body.textContent =
    "Names and contents are encrypted with your join secret before they travel. Only devices that joined can decrypt them.";
  if (info?.terminating) {
    body.append(
      " ",
      (info.terminatingVia || "The tunnel") +
        " can still see paths, proof, pinProof, and timing—not the PIN digits or those encrypted bytes.",
    );
  }
  box.append(head, body);
  root.append(box);
}

export function paintConnection(root, info) {
  if (!root) return;
  root.replaceChildren();
  if (!info) return;
  paintSecuritySummary(root, info);
  const path = profileView(info.profile);
  addSection(root, "Connection", "route", [
    ["Path", "", { profile: path }],
    ["TLS", info.version, {}],
    ["Cipher", info.cipher, {}],
  ].filter(([, value, opts]) => opts.profile || value));
  const kexRows = [];
  if (info.kex) {
    kexRows.push(["Negotiated", info.kex, { mono: true }]);
    if (info.preferredKex?.length) {
      kexRows.push(["Server preferred", info.preferredKex.join(", "), { mono: true }]);
    }
    kexRows.push([
      "Took preferred",
      "",
      {
        bool: info.preferredTaken,
        hint: info.preferredTaken ? "Used server’s first choice" : "Fell back to another group",
      },
    ]);
  } else if (info.preferredKex?.length) {
    kexRows.push(["Server preferred", info.preferredKex.join(", "), { mono: true }]);
  }
  addSection(root, "Key exchange", "lock", kexRows);
  const certRows = [];
  if (info.certAlgo) certRows.push(["Algorithm", info.certAlgo, {}]);
  if (info.certCN) certRows.push(["Name", info.certCN, { mono: true }]);
  if (info.certFingerprint) certRows.push(["Fingerprint", info.certFingerprint, { mono: true }]);
  addSection(root, "Certificate", "shield", certRows);
  const hopRows = [];
  if (info.terminating) {
    hopRows.push(["Terminating TLS", `Ends at ${info.terminatingVia || "the edge"}`, { warn: true }]);
  }
  if (info.quicInitialAes128) {
    hopRows.push(["QUIC Initial", "AES-128 opening packets (not CNSA 2.0)", { warn: true }]);
  }
  if (info.note) hopRows.push(["Note", info.note, {}]);
  addSection(root, "This hop", "alert", hopRows);
  paintFileEncryptionNote(root, info);
}

export function paintShareConnection(root, origin, devices) {
  if (!root) return;
  root.replaceChildren();
  const share = document.createElement("div");
  const title = document.createElement("p");
  title.className = "tls-section";
  title.append(icon("wifi"), "This share");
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
