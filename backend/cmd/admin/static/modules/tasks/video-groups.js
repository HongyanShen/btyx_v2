const expanded = new Set();

function showGroup(button, open) {
  const rows = document.getElementById(button.getAttribute("aria-controls"));
  if (!rows) return;
  rows.hidden = !open;
  button.setAttribute("aria-expanded", String(open));
  button.querySelector("[data-toggle-label]").textContent = open
    ? "收起"
    : "展开";
}

document.addEventListener("click", (event) => {
  const button = event.target.closest?.("[data-video-group]");
  if (!button) return;
  const key = button.dataset.videoGroup;
  const open = button.getAttribute("aria-expanded") !== "true";
  if (open) expanded.add(key);
  else expanded.delete(key);
  showGroup(button, open);
});

function restore() {
  for (const button of document.querySelectorAll("[data-video-group]")) {
    showGroup(button, expanded.has(button.dataset.videoGroup));
  }
}

document.addEventListener("htmx:afterSwap", restore);
document.addEventListener("htmx:historyRestore", restore);
