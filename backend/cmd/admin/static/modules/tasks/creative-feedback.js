const flashKey = () =>
  "creative-feedback:" + location.pathname + location.search;

export function showCreativeSuccess() {
  const workspace = document.getElementById("workspace-content");
  if (!workspace) return;
  let message;
  try {
    message = sessionStorage.getItem(flashKey());
    sessionStorage.removeItem(flashKey());
  } catch {
    return;
  }
  if (!message) return;
  const notice = document.createElement("div");
  notice.className = "server-toast creative-success";
  notice.setAttribute("role", "status");
  notice.textContent = message;
  workspace.prepend(notice);
}

export function finishCreativeAction(message) {
  try {
    sessionStorage.setItem(flashKey(), message);
  } catch {
    // Refresh the saved data even when the browser disallows session storage.
  }
  location.reload();
}

export function showCreativeAction(trigger, execute) {
  const rejectingWork = trigger.hasAttribute("data-reject-work");
  const dialog = document.getElementById(
    rejectingWork ? "creative-reject-dialog" : "creative-action-dialog",
  );
  if (!dialog || dialog.open) return;
  const form = dialog.querySelector("form");
  const cancel = dialog.querySelector("[data-close-dialog]");
  const accept = form.querySelector("[type=submit]");
  const error = dialog.querySelector('[role="alert"]');
  const reason = form.elements.reason;
  const example = form.querySelector("[data-reject-example]");
  const { actionTitle, confirm, subject, accept: label } = trigger.dataset;
  dialog.querySelector("h3").textContent = actionTitle;
  if (!rejectingWork) {
    dialog.querySelector("#creative-action-description").textContent = confirm;
  }
  dialog.querySelector("[data-action-subject]").textContent = subject;
  dialog.toggleAttribute("data-caution", trigger.hasAttribute("data-caution"));
  if (reason) {
    reason.value = "";
    reason.removeAttribute("aria-invalid");
  }
  error.hidden = true;
  error.textContent = "";
  function pending(busy) {
    form.setAttribute("aria-busy", String(busy));
    accept.disabled = busy;
    cancel.disabled = busy;
    if (reason) reason.readOnly = busy;
    if (example) example.disabled = busy;
    accept.textContent = busy ? "正在提交…" : label;
  }
  pending(false);
  if (reason)
    reason.oninput = () => {
      reason.removeAttribute("aria-invalid");
      error.hidden = true;
    };
  if (example)
    example.onclick = () => {
      reason.value = "画面里出现了别的品牌 logo（示例）";
      reason.dispatchEvent(new Event("input"));
      reason.focus();
    };
  form.onsubmit = async (event) => {
    event.preventDefault();
    if (accept.disabled) return;
    if (rejectingWork && !reason.value.trim()) {
      error.textContent = "驳回要写原因";
      error.hidden = false;
      reason.setAttribute("aria-invalid", "true");
      reason.focus();
      return;
    }
    error.hidden = true;
    pending(true);
    try {
      const message = await execute(reason?.value.trim());
      if (dialog.isConnected) finishCreativeAction(message);
    } catch (failure) {
      pending(false);
      error.textContent = failure.message || "提交失败，请稍后重试。";
      error.hidden = false;
      accept.focus();
    }
  };
  dialog.oncancel = (event) => {
    if (accept.disabled) event.preventDefault();
  };
  dialog.onclose = () => {
    form.onsubmit = null;
    if (reason) reason.oninput = null;
    if (example) example.onclick = null;
    dialog.oncancel = null;
    dialog.onclose = null;
    trigger.focus({ preventScroll: true });
  };
  dialog.showModal();
  (rejectingWork ? reason : cancel).focus();
}

export function showFileError(trigger, message) {
  const template = document.getElementById("creative-file-error");
  if (!trigger.isConnected || !template) return;
  trigger.parentElement.querySelector(".file-feedback")?.remove();
  const notice = template.content.firstElementChild.cloneNode(true);
  notice.querySelector("p").textContent =
    message || "暂时无法获取附件，请稍后重试。";
  notice.querySelector("[data-retry]").onclick = () => {
    trigger.focus();
    trigger.click();
  };
  notice.querySelector("[data-dismiss]").onclick = () => {
    notice.remove();
    trigger.focus();
  };
  trigger.after(notice);
}
