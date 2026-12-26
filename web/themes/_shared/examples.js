document.querySelectorAll("[data-buckets]").forEach((root) => {
  root.addEventListener("click", (event) => {
    const btn = event.target.closest("[data-bucket-btn]");
    if (!btn || !root.contains(btn)) return;
    const id = btn.getAttribute("data-bucket-btn");
    root.querySelectorAll("[data-bucket-btn]").forEach((b) => {
      b.setAttribute("aria-pressed", b === btn ? "true" : "false");
    });
    root.querySelectorAll("[data-bucket-panel]").forEach((panel) => {
      panel.hidden = panel.getAttribute("data-bucket-panel") !== id;
    });
  });
});
