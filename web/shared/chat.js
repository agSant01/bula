const $ = (id) => document.getElementById(id);

function who(msg) {
  switch (msg.kind) {
    case "you":
      return "You";
    case "host":
      return "Sender";
    case "peer":
      return msg.from || "Them";
    default:
      return "Them";
  }
}

function clock(at) {
  if (!at) return "";
  return new Date(at * 1000).toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });
}

function line(msg) {
  const item = document.createElement("li");
  item.className = "chat-line is-" + (msg.kind || "peer");
  item.dataset.id = String(msg.id || "");
  const meta = document.createElement("div");
  meta.className = "chat-meta";
  const name = document.createElement("span");
  name.className = "chat-who";
  name.textContent = who(msg);
  meta.append(name);
  if (msg.at) {
    const time = document.createElement("time");
    time.className = "chat-at";
    time.dateTime = new Date(msg.at * 1000).toISOString();
    time.textContent = clock(msg.at);
    meta.append(time);
  }
  const text = document.createElement("p");
  text.className = "chat-text";
  text.textContent = msg.text;
  item.append(meta, text);
  return item;
}

function stickToBottom(list) {
  const slack = 56;
  return list.scrollHeight - list.scrollTop - list.clientHeight < slack;
}

// paintChat redraws one private thread. Recipients only ever get theirs.
export function paintChat(id, log) {
  const list = $(id);
  if (!list) return;
  const msgs = log?.msgs || [];
  const nearBottom = stickToBottom(list) || list.dataset.pinned !== "1";
  const shown = [...list.querySelectorAll(".chat-line")].map((el) => el.dataset.id);
  const next = msgs.map((msg) => String(msg.id || ""));
  const same = shown.length === next.length && shown.every((id, i) => id === next[i]);
  if (!same) {
    list.replaceChildren(...msgs.map(line));
  }
  list.hidden = msgs.length === 0;
  const empty = list.parentElement?.querySelector(".chat-empty");
  if (empty) empty.hidden = msgs.length > 0;
  if (nearBottom) list.scrollTop = list.scrollHeight;
  list.dataset.pinned = "1";
  return msgs.length;
}

export function bindChat(ids, send) {
  const form = $(ids.form);
  const input = $(ids.input);
  if (!form || !input) return;
  const error = ids.error ? $(ids.error) : null;
  const resize = () => {
    input.style.height = "0";
    input.style.height = Math.min(input.scrollHeight, 7.5 * 16) + "px";
  };
  input.addEventListener("input", resize);
  input.addEventListener("keydown", (event) => {
    if (event.key !== "Enter" || event.shiftKey) return;
    event.preventDefault();
    form.requestSubmit();
  });
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const text = input.value.trim();
    if (!text || form.classList.contains("is-busy")) return;
    form.classList.add("is-busy");
    if (error) error.textContent = "";
    try {
      await send(text);
      input.value = "";
      resize();
    } catch (err) {
      if (error) error.textContent = String(err?.message || err);
    } finally {
      form.classList.remove("is-busy");
      input.focus();
    }
  });
  resize();
}

export function emptyInbox() {
  return { rev: 0, threads: [] };
}

export function threadFor(inbox, peer) {
  return (inbox?.threads || []).find((thread) => thread.peer === peer) || { peer, rev: 0, msgs: [] };
}
