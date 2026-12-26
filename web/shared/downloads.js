import { countFiles, fileRow, formatBytes, setButton, totalSize } from "./format.js";

const $ = (id) => document.getElementById(id);

// createDownloads keeps the file list on screen in step with the share.
// fetchFile(file, onDone) downloads one file and may return a note to show.
export function createDownloads(fetchFile) {
  const rows = new Map();
  let shown = false;
  $("download-all").addEventListener("click", downloadAll);

  function update(files) {
    const current = new Set(files.map((file) => file.id));
    for (const [id, entry] of rows) {
      if (!current.has(id) && !entry.busy()) {
        entry.row.remove();
        rows.delete(id);
      }
    }
    const added = files.filter((file) => !rows.has(file.id));
    for (const file of added) {
      const entry = downloadRow(file, fetchFile);
      if (shown) entry.row.classList.add("is-new");
      rows.set(file.id, entry);
      $("file-list").append(entry.row);
    }
    $("files-title").textContent = files.length ? countFiles(files) : "No files yet";
    $("files-size").textContent = files.length
      ? totalSize(files) + " in total"
      : "Connected. Files appear here as soon as the sender adds them.";
    $("download-all").hidden = files.length < 2;
    if (shown && added.length) $("files-news").textContent = countFiles(added) + " added";
    shown = true;
    return added;
  }

  async function downloadAll() {
    $("download-all").disabled = true;
    for (const entry of [...rows.values()]) {
      if (!entry.saved()) await entry.download();
    }
    $("download-all").disabled = false;
  }

  function reset() {
    rows.clear();
    $("file-list").replaceChildren();
    $("files-news").textContent = "";
    shown = false;
  }

  return { update, reset, download: (id) => rows.get(id)?.download() };
}

function downloadRow(file, fetchFile) {
  const { row, note } = fileRow(file);
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "btn";
  setButton(btn, "download", "Download");
  btn.setAttribute("aria-label", "Download " + file.name);
  btn.addEventListener("click", download);
  row.append(btn);

  async function download() {
    if (btn.disabled) return;
    btn.disabled = true;
    btn.classList.remove("is-done");
    note.classList.remove("is-bad");
    const bar = document.createElement("progress");
    bar.max = file.size || 1;
    bar.value = 0;
    bar.setAttribute("aria-label", "Downloading " + file.name);
    row.append(bar);
    try {
      const saved = await fetchFile(file, (done) => {
        bar.value = done;
        note.textContent = formatBytes(done) + " of " + formatBytes(file.size);
      });
      note.textContent = saved || formatBytes(file.size);
      setButton(btn, "check", "Downloaded");
      btn.classList.add("is-done");
    } catch {
      note.textContent = "Download failed before it finished. Try again.";
      note.classList.add("is-bad");
      setButton(btn, "download", "Try again");
    } finally {
      bar.remove();
      btn.disabled = false;
    }
  }

  return { row, download, busy: () => btn.disabled, saved: () => btn.classList.contains("is-done") };
}
