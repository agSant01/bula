const $ = (id) => document.getElementById(id);

// Sending and receiving run side by side. Each tab remembers its own screen.
const screens = { send: "idle", receive: "join" };
const views = ["idle", "live", "join", "sheet", "settings"];
let tab = "send";
let settingsOpen = false;
let leavingSettings = null;

export function onLeavingSettings(fn) {
  leavingSettings = fn;
}

function hideSettings() {
  if (settingsOpen) leavingSettings?.();
  settingsOpen = false;
}

// openTab brings one side to the front. The other side keeps running.
export function openTab(name) {
  hideSettings();
  tab = name;
  render();
}

export function openSettings() {
  settingsOpen = true;
  render();
}

export function closeSettings() {
  hideSettings();
  render();
}

export function settingsShown() {
  return settingsOpen;
}

// setScreen changes one side without taking the person away from the other.
export function setScreen(name, id) {
  hideSettings();
  screens[name] = id;
  render();
}

export function isShown(id) {
  if (settingsOpen) return id === "settings";
  return screens[tab] === id;
}

function showView(el, on) {
  el.classList.toggle("is-off", !on);
  el.inert = !on;
  el.toggleAttribute("aria-hidden", !on);
}

function render() {
  for (const id of views) showView($(id), isShown(id));
  for (const name of Object.keys(screens)) $("tab-" + name).setAttribute("aria-pressed", !settingsOpen && name === tab);
  $("tab-settings")?.setAttribute("aria-pressed", settingsOpen);
  $("sending").hidden = screens.send !== "live";
  $("receiving").hidden = screens.receive !== "sheet";
  $("connected").hidden = $("stop").hidden = !isShown("live");
}
