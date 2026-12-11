import { post } from "../../api/client.js";

function showPreview(form, preview) {
  form.querySelector("[data-reminder-edit]").hidden = preview;
  form.querySelector("[data-reminder-preview]").hidden = !preview;
  form.querySelector("[data-reminder-back]").hidden = !preview;
  const submit = form.querySelector("[type=submit]");
  submit.textContent = preview ? "确认发送" : "预览文案";
  form.querySelector("output").textContent = "";
}

document.addEventListener("click", (event) => {
  const open = event.target.closest("[data-creative-remind]");
  if (open) {
    const dialog = document.getElementById(
      "creative-reminder-" + open.dataset.creativeRemind,
    );
    const form = dialog.querySelector("form");
    form.reset();
    showPreview(form, false);
    dialog.showModal();
    return;
  }
  const form = event.target.closest("form[data-reminder-work]");
  if (!form || form.dataset.busy) return;
  if (event.target.closest("[data-reminder-cancel]"))
    form.closest("dialog").close();
  if (event.target.closest("[data-reminder-back]")) showPreview(form, false);
});

document.addEventListener("submit", async (event) => {
  const form = event.target.closest("form[data-reminder-work]");
  if (!form) return;
  event.preventDefault();
  if (form.dataset.busy) return;
  const option = form.querySelector("input:checked");
  const note = form.elements.note.value.trim();
  const output = form.querySelector("output");
  const body = form.querySelector("[data-reminder-body]");
  if (form.querySelector("[data-reminder-preview]").hidden) {
    if (option.value === "custom" && !note) {
      output.textContent = "请填写自定义提醒内容";
      form.elements.note.focus();
      return;
    }
    const message = option.dataset.message;
    body.textContent =
      form.dataset.title +
      "：" +
      message +
      (note && message ? "\n补充说明：" : "") +
      note;
    showPreview(form, true);
    return;
  }
  const dialog = form.closest("dialog");
  const blockCancel = (event) => event.preventDefault();
  dialog.addEventListener("cancel", blockCancel);
  form.dataset.busy = "true";
  for (const button of form.querySelectorAll("button")) button.disabled = true;
  output.textContent = "发送中…";
  try {
    form.dataset.key = await post(
      "/creative/works/" + form.dataset.reminderWork + "/remind",
      { kind: option.value, note, preview: body.textContent },
      form.dataset.key,
    );
    const trigger = dialog
      .closest(".creative-roster")
      .querySelector(
        '[data-creative-remind="' + form.dataset.reminderWork + '"]',
      );
    trigger.nextElementSibling.textContent = "已催办";
    dialog.close();
  } catch (error) {
    output.textContent = error.message;
  } finally {
    delete form.dataset.busy;
    dialog.removeEventListener("cancel", blockCancel);
    for (const button of form.querySelectorAll("button"))
      button.disabled = false;
  }
});
