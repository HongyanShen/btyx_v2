import { fileProgress, upload } from "../../api/files.js";

function showReplacement(widget, entries) {
  const replaced = entries.length > 0;
  const picker = widget.querySelector("[data-flag-picker]");
  const caption = widget.querySelector("[data-replacement-material]");
  caption.textContent = entries.map((entry) => entry.name).join("、");
  caption.hidden = !replaced;
  widget.querySelector("[data-original-material]").hidden = replaced;
  widget.querySelector(".flag-replaced").hidden = !replaced;
  widget.querySelector("[data-flag-restore]").hidden = !replaced;
  widget.querySelector("[data-pick-caption]").textContent = replaced
    ? "重新上传"
    : "＋ 换成改过的" + picker.dataset.media;
  widget.querySelector("[data-replacement-ids]").replaceChildren(
    ...entries.map((entry) => {
      const input = document.createElement("input");
      input.type = "hidden";
      input.name = "files";
      input.value = entry.id;
      return input;
    }),
  );
}

document.addEventListener("click", (event) => {
  const restore = event.target.closest?.("[data-flag-restore]");
  if (!restore) return;
  const widget = restore.closest("[data-flag-files]");
  showReplacement(widget, []);
  widget.querySelector("[data-upload-status]").hidden = true;
});

document.addEventListener("change", async (event) => {
  const picker = event.target;
  if (!picker.matches?.("[data-flag-picker]") || !picker.files.length) return;
  const widget = picker.closest("[data-flag-files]");
  const submit = picker.form.querySelector("button[type=submit]");
  const restore = widget.querySelector("[data-flag-restore]");
  const status = widget.querySelector("[data-upload-status]");
  const files = Array.from(picker.files);
  picker.value = "";
  status.hidden = false;
  if (
    files.length > 9 ||
    (files.some((file) => file.type === "video/mp4") && files.length !== 1)
  ) {
    status.textContent = "请选择一个视频或最多 9 张图片";
    return;
  }
  widget.setAttribute("aria-busy", "true");
  picker.disabled = restore.disabled = submit.disabled = true;
  status.textContent = "正在上传并确认…";
  const controller = new AbortController();
  const cancel = document.createElement("button");
  cancel.type = "button";
  cancel.textContent = "取消上传";
  cancel.onclick = () => controller.abort();
  status.append(cancel);
  try {
    const results = await Promise.allSettled(
      files.map((file) =>
        upload(file, false, fileProgress(status, file), controller.signal),
      ),
    );
    controller.signal.throwIfAborted();
    const failure = results.find((result) => result.status === "rejected");
    if (failure) throw failure.reason;
    showReplacement(
      widget,
      results.map((result, i) => ({ id: result.value, name: files[i].name })),
    );
    status.hidden = true;
  } catch (error) {
    status.textContent = controller.signal.aborted
      ? "已取消上传"
      : error instanceof Error
        ? error.message
        : "上传失败，请重试";
  } finally {
    widget.removeAttribute("aria-busy");
    picker.disabled = restore.disabled = submit.disabled = false;
  }
});
