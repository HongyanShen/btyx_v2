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
  const limit = media === "images" ? 9 : 1;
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
        : "仅可上传 1 个 MP4 视频";
    picker.value = "";
    return;
  }
  picker.disabled = true;
  submit.disabled = true;
  widget.setAttribute("aria-busy", "true");
  syncMarketingFilePicker(widget);
  status.hidden = false;
  status.textContent = "正在上传并确认…";
  try {
    const results = await Promise.allSettled(
      files.map((file) =>
        upload(file, widget.hasAttribute("data-creative-material")),
      ),
    );
    if (widget.isConnected) {
      let count = 0;
      let failure = "";
      for (const [index, result] of results.entries()) {
        if (result.status === "fulfilled") {
          list.append(
            attachmentItem(
              result.value,
              list.children.length + 1,
              widget.dataset.canDownload === "true",
              !!media,
              media === "mixed" ? files[index].name : "",
            ),
          );
          count++;
        } else {
          failure ||=
            result.reason instanceof Error
              ? result.reason.message
              : "上传失败，请重试";
        }
      }
      if (media) observeMarketingCovers(list);
      const unit = media === "images" ? "张" : "个";
      status.textContent = failure
        ? files.length === 1
          ? failure
          : `已上传 ${count} ${unit}，${files.length - count} ${unit}失败。${failure}`
        : count === 1
          ? "文件已上传"
          : `已上传 ${count} ${unit}${media === "images" ? "图片" : "文件"}`;
      if (media === "mixed" && !failure) status.hidden = true;
    }
  } catch (error) {
    status.textContent =
      error instanceof Error ? error.message : "上传失败，请重试";
  } finally {
    widget.removeAttribute("aria-busy");
    picker.value = "";
    picker.disabled = false;
    submit.disabled = false;
    syncMarketingFilePicker(widget);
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
