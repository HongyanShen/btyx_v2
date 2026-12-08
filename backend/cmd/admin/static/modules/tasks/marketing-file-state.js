export function syncMarketingFilePicker(widget) {
  const picker = widget.querySelector("[data-file-picker]");
  const pickerLabel = widget.querySelector("[data-media-picker-label]");
  const fieldLabel = widget.querySelector("[data-media-field-label]");
  const kind = widget.closest("form")?.querySelector("input[name='kind']");
  if (!widget.matches("[data-marketing-files]") || !kind) return;
  const images = kind.value === "images";
  const batch = !images && widget.hasAttribute("data-video-batch");
  const limit = images ? 9 : batch ? Infinity : 1;
  const items = [...widget.querySelectorAll("[data-file-item]")];
  const occupied =
    items.length + widget.querySelectorAll("[data-upload-slot]").length;
  const busy = widget.getAttribute("aria-busy") === "true";
  widget.dataset.media = kind.value;
  if (picker) {
    picker.multiple = images || batch;
    picker.accept = images
      ? "image/jpeg,image/png,image/gif,image/webp"
      : "video/mp4";
    picker.disabled = busy || occupied >= limit;
  }
  if (pickerLabel) {
    pickerLabel.hidden = occupied >= limit;
    pickerLabel.textContent = images
      ? "＋ 上传图片（最多 9 张）"
      : "＋ 上传视频";
  }
  if (fieldLabel) fieldLabel.textContent = images ? "图片" : "视频文件";
  for (const choice of widget
    .closest("form")
    ?.querySelectorAll("[data-marketing-kind]") ?? [])
    choice.disabled = !!choice.form.querySelector(
      "[data-file-item], [data-upload-slot], [data-extra-images]",
    );
  const form = widget.closest("form");
  const mode = form.elements.caption_mode;
  if (mode) {
    const add = form.querySelector("[data-add-image-group]");
    if (add) add.hidden = !images;
    const separate = mode.value === "each";
    const caption = widget.querySelector("[name=image_caption]");
    const count = widget.querySelector("[name=image_count]");
    if (count && images) {
      const groups = [...form.querySelectorAll("[data-marketing-files]")];
      for (const [i, group] of groups.entries()) {
        group.querySelector("[data-media-field-label]").textContent =
          "第 " + (i + 1) + " 条图文";
      }
    }
    if (count) {
      count.disabled = !images;
      count.value = items.length;
      caption.disabled = caption.hidden = !images || !separate;
      caption.required = !caption.disabled;
    }
    form.elements.body.required = !separate;
    form.elements.body.closest(".marketing-form-row").hidden = separate;
    for (const item of items) {
      let caption = item.querySelector("textarea");
      if (!caption && batch) {
        caption = document.createElement("textarea");
        caption.name = "video_caption";

        item.append(caption);
      }
      if (caption) {
        const number =
          Array.from(item.parentElement.children).indexOf(item) + 1;
        caption.placeholder = "第 " + number + " 条视频的发布文案";
        caption.setAttribute("aria-label", caption.placeholder);
        caption.hidden = caption.disabled = !batch || !separate;
        caption.required = separate;
      }
    }
  }
  items.forEach((item, index) => {
    const preview = item.querySelector("[data-gallery-single]");
    preview?.setAttribute("aria-label", `预览附件 ${index + 1}`);
  });
}

document.addEventListener("change", (event) => {
  if (event.target.name === "caption_mode") {
    for (const widget of event.target.form.querySelectorAll(
      "[data-marketing-files]",
    ))
      syncMarketingFilePicker(widget);
  }
});

document.addEventListener("click", (event) => {
  const add = event.target.closest?.("[data-add-image-group]");
  if (add) {
    const widget = add.form
      .querySelector("[data-marketing-files]")
      .cloneNode(true);
    widget.dataset.extraImages = "";
    widget.removeAttribute("aria-busy");
    widget.querySelector("[data-file-list]").replaceChildren();
    widget.querySelector("[data-file-status]").textContent = "";
    const picker = widget.querySelector("[data-file-picker]");
    picker.value = "";
    picker.id = "marketing-image-" + crypto.randomUUID();
    widget.querySelector("[data-media-picker-label]").htmlFor = picker.id;
    widget.querySelector("[name=image_caption]").value = "";
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "server-button";
    remove.dataset.removeImageGroup = "";
    remove.textContent = "移除此条图文";
    widget.append(remove);
    add.before(widget);
    syncMarketingFilePicker(widget);
  }
  const remove = event.target.closest?.("[data-remove-image-group]");
  if (remove) {
    const widget = remove.closest("[data-extra-images]");
    if (widget.hasAttribute("aria-busy")) return;
    const first = remove.form.querySelector("[data-marketing-files]");
    widget.remove();
    syncMarketingFilePicker(first);
  }
});
