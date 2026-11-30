import { download } from "../../api/files.js";
import { watchMarketingPreview } from "./marketing-preview.js";
import {
  observeMarketingCovers,
  releaseMarketingCovers,
} from "./marketing-covers.js";
export function openMarketingGallery(dialog, trigger) {
  const single = trigger.dataset.gallerySingle;
  const group = trigger.closest("[data-file-list]");
  const groupFiles = group?.querySelectorAll("input[name='files']");
  const ids =
    single && groupFiles?.length
      ? Array.from(groupFiles, (input) => input.value)
      : single
        ? [single]
        : [...trigger.querySelectorAll("[data-gallery-id]")].flatMap(
            (node) => node.dataset.galleryId || [],
          );
  const name = dialog.querySelector("[data-gallery-name]");
  const stage = dialog.querySelector("[data-gallery-stage]");
  const message = dialog.querySelector("[data-gallery-message]");
  const media = dialog.querySelector("[data-gallery-media]");
  const image = dialog.querySelector("[data-gallery-image]");
  const video = dialog.querySelector("[data-gallery-video]");
  const strip = dialog.querySelector("[data-gallery-strip]");
  const full = dialog.querySelector("[data-gallery-fullscreen]");
  const save = dialog.querySelector("[data-gallery-download]");
  if (
    !ids.length ||
    !name ||
    !stage ||
    !message ||
    !media ||
    !image ||
    !video ||
    !strip ||
    !full ||
    !save ||
    dialog.open
  )
    return;
  const controls = {
    name,
    stage,
    message,
    media,
    image,
    video,
    strip,
    full,
    save,
  };
  const abort = new AbortController();
  const listener = { signal: abort.signal };
  dialog.addEventListener(
    "htmx:beforeCleanupElement",
    (event) => {
      if (event.target === dialog && dialog.open) dialog.close();
    },
    listener,
  );
  const thumbnails = [];
  let index = 0;
  let preview;
  let release;
  let swipe = 0;
  const allowLocal = dialog.dataset.allowLocal === "true";
  const reset = () => {
    preview?.abort();
    controls.video.pause();
    controls.video.removeAttribute("src");
    controls.video.removeAttribute("poster");
    controls.video.load();
    controls.image.removeAttribute("src");
    controls.image.hidden = true;
    controls.video.hidden = true;
    controls.media.hidden = true;
    controls.full.hidden = true;
    controls.save.hidden = true;
    release?.();
    release = undefined;
  };
  function show(next) {
    index = Math.max(0, Math.min(next, ids.length - 1));
    reset();
    controls.name.textContent = "";
    controls.message.hidden = false;
    controls.message.textContent =
      thumbnails[index]?.dataset.previewMessage ||
      (ids[index] ===
        (trigger.dataset.gallerySingle || trigger.dataset.galleryAsset) &&
        trigger.dataset.previewMessage) ||
      "正在加载";
    for (let i = 0; i < thumbnails.length; i++)
      thumbnails[i].setAttribute("aria-pressed", String(i === index));
    preview = new AbortController();
    watchMarketingPreview(
      ids[index],
      allowLocal,
      preview.signal,
      (source, status) => {
        if (source) {
          controls.name.textContent = source.name;
          controls.name.title = source.name;
          controls.save.hidden = false;
        }
        if (status) {
          controls.message.textContent = status;
          return;
        }
        release = source.release;
        controls.message.hidden = true;
        controls.media.hidden = false;
        if (source.media_type === "video/mp4") {
          controls.video.setAttribute("aria-label", source.name);
          controls.video.hidden = false;
          controls.media.classList.add("attachment-video-preview");
          if (source.poster_url) controls.video.poster = source.poster_url;
          controls.video.src = source.url;
          controls.full.hidden = false;
        } else {
          controls.image.alt = source.name;
          controls.image.hidden = false;
          controls.media.classList.remove("attachment-video-preview");
          controls.image.src = source.url;
        }
      },
    );
  }
  strip.replaceChildren();
  if (ids.length > 1) {
    ids.forEach((id, number) => {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "attachment-thumbnail";
      button.setAttribute("aria-label", `预览附件 ${number + 1}`);
      button.dataset.galleryAsset = id;
      const cover = document.createElement("span");
      cover.setAttribute("data-gallery-placeholder", "");
      cover.textContent = String(number + 1);
      button.append(cover);
      button.addEventListener("click", () => void show(number), listener);
      thumbnails.push(button);
      strip.append(button);
    });
    observeMarketingCovers(strip);
  }
  dialog.addEventListener(
    "keydown",
    (event) => {
      if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
        if (event.target === video) return;
        event.preventDefault();
        void show(index + (event.key === "ArrowLeft" ? -1 : 1));
      }
    },
    listener,
  );
  stage.addEventListener(
    "touchstart",
    (event) => {
      swipe = event.touches[0]?.clientX ?? 0;
    },
    listener,
  );
  stage.addEventListener(
    "touchend",
    (event) => {
      const delta = (event.changedTouches[0]?.clientX ?? swipe) - swipe;
      if (!video.hidden || Math.abs(delta) < 45) return;
      void show(index + (delta > 0 ? -1 : 1));
    },
    listener,
  );
  for (const element of [image, video])
    element.addEventListener(
      "error",
      () => {
        if (element.hidden) return;
        controls.media.hidden = true;
        controls.message.hidden = false;
        controls.message.textContent = "附件暂时无法预览";
      },
      listener,
    );
  full.addEventListener(
    "click",
    () => {
      const change = document.fullscreenElement
        ? document.exitFullscreen()
        : media.requestFullscreen();
      void change.catch(() => {
        controls.message.hidden = false;
        controls.message.textContent = "暂时无法切换全屏";
      });
    },
    listener,
  );
  document.addEventListener(
    "fullscreenchange",
    () => {
      const playing = document.fullscreenElement === media;
      full.textContent = playing ? "退出全屏" : "全屏播放";
      if (playing) media.append(full);
      else dialog.querySelector("footer")?.prepend(full);
      full.classList.toggle("is-fullscreen", playing);
    },
    listener,
  );
  save.addEventListener(
    "click",
    () => {
      void download(ids[index]).catch((error) => {
        controls.message.hidden = false;
        controls.message.textContent =
          error instanceof Error ? error.message : "附件暂时无法下载";
      });
    },
    listener,
  );
  dialog.addEventListener(
    "close",
    () => {
      abort.abort();
      reset();
      releaseMarketingCovers(strip);
      dialog.querySelector("footer")?.prepend(full);
      full.classList.remove("is-fullscreen");
      full.textContent = "全屏播放";
      strip.replaceChildren();
    },
    { once: true },
  );
  dialog.showModal();
  void show(single ? ids.indexOf(single) : 0);
}
