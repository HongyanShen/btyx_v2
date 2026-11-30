import { watchMarketingPreview } from "./marketing-preview.js";

const covers = "[data-gallery-asset], [data-gallery-single]";
const observed = new WeakSet();
const releases = new WeakMap();
const watchers = new WeakMap();
let observer;

export function observeMarketingCovers(root) {
  for (const button of root.querySelectorAll(covers)) {
    if (observed.has(button)) continue;
    observer ??= new IntersectionObserver((entries) => {
      for (const entry of entries) {
        if (entry.isIntersecting) loadCover(entry.target);
        else stopWatching(entry.target);
      }
    });
    observed.add(button);
    observer.observe(button);
  }
}

function stopWatching(button) {
  watchers.get(button)?.abort();
  watchers.delete(button);
}

function loadCover(button) {
  const id = button.dataset.gallerySingle || button.dataset.galleryAsset;
  const placeholder = button.querySelector("[data-gallery-placeholder]");
  if (!id || !placeholder || watchers.has(button) || !button.isConnected)
    return;
  const allowLocal =
    button.closest("[data-allow-local]")?.dataset.allowLocal === "true";
  const controller = new AbortController();
  watchers.set(button, controller);
  watchMarketingPreview(id, allowLocal, controller.signal, (source, status) => {
    if (!button.isConnected) {
      source?.release?.();
      releaseCover(button);
      return;
    }
    if (status) {
      placeholder.textContent = status;
      button.dataset.previewMessage = status;
      return;
    }
    delete button.dataset.previewMessage;
    observer.unobserve(button);
    stopWatching(button);
    if (source.release) releases.set(button, source.release);
    const isVideo = source.media_type === "video/mp4";
    const media = document.createElement(
      isVideo && !source.poster_url ? "video" : "img",
    );
    media.addEventListener(
      "error",
      () => {
        placeholder.textContent = "预览暂不可用";
        button.querySelector(".attachment-play")?.remove();
        media.replaceWith(placeholder);
      },
      { once: true },
    );
    if (media instanceof HTMLVideoElement) {
      media.muted = true;
      media.preload = "metadata";
      media.playsInline = true;
      media.src = source.url + "#t=0.001";
    } else {
      media.alt = "";
      media.referrerPolicy = "no-referrer";
      media.src = source.poster_url || source.url;
    }
    if (isVideo) {
      const play = document.createElement("span");
      play.className = "attachment-play";
      play.textContent = "▶";
      placeholder.replaceWith(media, play);
    } else {
      placeholder.replaceWith(media);
    }
  });
}

function releaseCover(button) {
  if (!observed.delete(button)) return;
  stopWatching(button);
  observer.unobserve(button);
  releases.get(button)?.();
  releases.delete(button);
}

export function releaseMarketingCovers(root) {
  for (const button of root.querySelectorAll(covers)) releaseCover(button);
}

document.addEventListener("htmx:beforeCleanupElement", (event) => {
  releaseCover(event.detail.elt);
});
