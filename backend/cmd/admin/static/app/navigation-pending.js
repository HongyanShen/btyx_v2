import { get } from "../api/client.js";

function updateBadge(item, count) {
  let badge = item.querySelector(".nav-pending");
  if (!count) {
    if (badge) {
      badge.remove();
      item.removeAttribute("aria-description");
    }
    return;
  }
  const text = String(count);
  if (badge?.textContent === text) return;
  if (!badge) {
    badge = document.createElement("span");
    badge.className = "nav-pending";
    badge.setAttribute("aria-hidden", "true");
    item.append(badge);
  }
  badge.textContent = text;
  item.setAttribute("aria-description", `待办 ${count}`);
}

function startPolling() {
  let pending = false;
  let timer;
  async function refresh() {
    const workspace = document.querySelector("#admin-workspace");
    if (!workspace || document.hidden || pending) return;
    pending = true;
    try {
      const counts = await get("/navigation/pending");
      if (!workspace.isConnected) return;
      for (const group of workspace.querySelectorAll(".nav-section")) {
        let total = 0;
        for (const link of group.querySelectorAll("a[href]")) {
          const count = counts[link.pathname] ?? 0;
          updateBadge(link, count);
          total += count;
        }
        updateBadge(group.querySelector("summary"), total);
      }
    } catch {
      // Keep the last successful counts until the next poll.
    } finally {
      pending = false;
    }
  }
  function schedule() {
    window.clearInterval(timer);
    if (!document.hidden) timer = window.setInterval(refresh, 1000);
  }
  function visibilityChanged() {
    schedule();
    if (!document.hidden) void refresh();
  }
  document.addEventListener("visibilitychange", visibilityChanged);
  window.addEventListener(
    "auth-expired",
    () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", visibilityChanged);
    },
    { once: true },
  );
  schedule();
}

if (document.querySelector("#admin-workspace")) startPolling();
