import { upload } from "../../api/files.js";
import { observeMarketingCovers } from "../tasks/marketing-covers.js";
import { syncMarketingFilePicker } from "../tasks/marketing-file-state.js";
export async function uploadContentFile(picker, files) {
  const widget = picker.closest("[data-file-widget]");
  const list = widget?.querySelector("[data-file-list]");
  const status = widget?.querySelector("[data-file-status]");
  const submit = picker.form?.querySelector("button[type='submit']");
  if (!widget || !list || !status || !submit || picker.disabled) return;
  const media = widget.dataset.media;
  const images = ["image/jpeg", "image/png", "image/gif", "image/webp"];
  const batch = media === "video" && widget.hasAttribute("data-video-batch");
  const limit = media === "images" ? 9 : batch ? Infinity : 1;
  if (
    (media === "images" || media === "video") &&
    (files.length + list.children.length > limit ||
      files.some((file) =>
        media === "images"
          ? !images.includes(file.type)
          : file.type !== "video/mp4",
      ))
  ) {
    status.hidden = false;
    status.textContent =
      media === "images"
        ? "请选择 JPG、PNG、GIF 或 WebP 图片，最多 9 张"
        : batch
          ? "请选择 MP4 视频"
          : "仅可上传 1 个 MP4 视频";
    picker.value = "";
    return;
  }
  let completed = 0;
  let cancelled = 0;
  const slots = files.map((file) => {
    const slot = document.createElement("div");
    slot.className = "upload-slot";
    slot.dataset.uploadSlot = "";
    const ring = document.createElement("div");
    ring.className = "upload-ring";
    ring.setAttribute("role", "progressbar");
    ring.setAttribute("aria-label", file.name);
    ring.setAttribute("aria-valuemin", "0");
    ring.setAttribute("aria-valuemax", "100");
    const percent = document.createElement("span");
    ring.append(percent);
    const name = document.createElement("span");
    name.className = "upload-filename";
    name.textContent = file.name;
    name.title = file.name;
    const note = document.createElement("span");
    note.className = "upload-note";
    note.textContent = "等待上传";
    slot.append(ring, name, note);
    const controller = new AbortController();
    const cancel = document.createElement("button");
    cancel.type = "button";
    cancel.textContent = "取消上传";
    cancel.setAttribute("aria-label", "取消上传 " + file.name);
    cancel.onclick = () => {
      controller.abort();
      slot.remove();
      cancelled++;
      sync();
    };
    slot.append(cancel);
    list.append(slot);
    function progress(value) {
      const amount = Math.min(100, Math.round(value * 100));
      ring.style.setProperty("--progress", amount + "%");
      ring.setAttribute("aria-valuenow", String(amount));
      percent.textContent = amount + "%";
      if (amount === 100) note.textContent = "确认中";
    }
    progress(0);
    async function send() {
      if (controller.signal.aborted || !slot.isConnected) return;
      cancel.hidden = false;
      delete slot.dataset.uploadFailed;
      slot.querySelector(".upload-actions")?.remove();
      ring.hidden = false;
      note.textContent = "上传中";
      progress(0);
      try {
        const id = await upload(
          file,
          widget.hasAttribute("data-creative-material"),
          progress,
          controller.signal,
        );
        if (!slot.isConnected) return;
        const index = Array.from(list.children).indexOf(slot) + 1;
        const item = attachmentItem(
          id,
          index,
          widget.dataset.canDownload === "true",
          !!media,
          media === "mixed" || batch ? file.name : "",
        );
        slot.replaceWith(item);
        completed++;
        if (media) observeMarketingCovers(list);
      } catch (error) {
        if (!slot.isConnected) return;
        cancel.hidden = true;
        ring.hidden = true;
        slot.dataset.uploadFailed = "";
        note.textContent = error.message || "上传失败，请重试";
        const actions = document.createElement("div");
        actions.className = "upload-actions";
        const retry = document.createElement("button");
        retry.type = "button";
        retry.textContent = "重试";
        retry.onclick = async () => {
          const pending = send();
          sync();
          await pending;
          sync();
        };
        const remove = document.createElement("button");
        remove.type = "button";
        remove.textContent = "移除";
        remove.onclick = () => {
          slot.remove();
          sync();
        };
        actions.append(retry, remove);
        slot.append(actions);
      }
      sync();
    }
    return send;
  });
  function sync() {
    const pending = list.querySelector(
      "[data-upload-slot]:not([data-upload-failed])",
    );
    if (pending) widget.setAttribute("aria-busy", "true");
    else widget.removeAttribute("aria-busy");
    picker.disabled = !!pending;
    submit.disabled = !!picker.form.querySelector(
      "[data-upload-slot]:not([data-upload-failed]), [data-video-batch] [data-upload-failed]",
    );
    syncMarketingFilePicker(widget);
    const failed = list.querySelectorAll("[data-upload-failed]");
    const unit = media === "images" ? "张" : "个";
    status.hidden = !pending && !failed.length && media === "mixed";
    status.textContent = pending
      ? "正在上传并确认…"
      : failed.length
        ? `已上传 ${completed} ${unit}，${failed.length} ${unit}失败。`
        : `已上传 ${completed} ${unit}`;
    if (cancelled && !pending) {
      status.hidden = false;
      status.textContent += "，已取消 " + cancelled + " " + unit;
    }
  }
  sync();
  picker.value = "";
  for (let offset = 0; offset < slots.length; offset += 4) {
    await Promise.all(slots.slice(offset, offset + 4).map((send) => send()));
  }
}
function attachmentItem(id, number, canDownload, gallery, filename) {
  const row = document.createElement("div");
  row.setAttribute("data-file-item", "");
  const reference = document.createElement("input");
  reference.type = "hidden";
  reference.name = "files";
  reference.value = id;
  const remove = document.createElement("button");
  remove.type = "button";
  remove.className = "server-plain-button";
  remove.setAttribute("data-file-remove", "");
  remove.textContent = "移除";
  if (filename) remove.setAttribute("aria-label", `移除 ${filename}`);
  const attachment = canDownload
    ? document.createElement("button")
    : document.createElement("span");
  if (attachment instanceof HTMLButtonElement) {
    attachment.type = "button";
    if (gallery) {
      attachment.className = "attachment-thumbnail";
      attachment.dataset.gallerySingle = id;
      attachment.setAttribute(
        "aria-label",
        filename ? `预览 ${filename}` : `预览附件 ${number}`,
      );
      if (filename) attachment.title = filename;
      const placeholder = document.createElement("span");
      placeholder.dataset.galleryPlaceholder = "";
      placeholder.textContent = "预览";
      attachment.append(placeholder);
    } else {
      attachment.className = "server-plain-button";
      attachment.dataset.fileDownload = id;
      attachment.textContent = `查看附件 ${number}`;
    }
  } else {
    attachment.textContent = filename || `附件 ${number}`;
  }
  row.append(reference, attachment);
  if (filename && canDownload) {
    const caption = document.createElement("span");
    caption.textContent = filename;
    caption.title = filename;
    row.append(caption);
  }
  row.append(remove);
  return row;
}
