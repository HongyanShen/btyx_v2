function expand(node, open) {
  node
    .querySelector("[data-recipient-toggle]")
    .setAttribute("aria-expanded", String(open));
  node.querySelector(".recipient-branches").hidden = !open;
}

function filterRecipients(picker) {
  const query = picker
    .querySelector("[data-recipient-search]")
    .value.trim()
    .toLocaleLowerCase();
  const nodes = [...picker.querySelectorAll("[data-recipient-node]")];
  for (const node of nodes) {
    const accountMatch =
      query &&
      [...node.querySelectorAll("fieldset:not([hidden]) [data-handle]")].some(
        (input) => input.dataset.handle.toLocaleLowerCase().includes(query),
      );
    const name = node.querySelector("[data-recipient-option]").dataset.label;
    node.hidden = !name.toLocaleLowerCase().includes(query) && !accountMatch;
    if (accountMatch) expand(node, true);
  }
  picker.querySelector("[data-recipient-empty]").hidden =
    !nodes.length || nodes.some((node) => !node.hidden);
}

function syncRecipient(node) {
  const picker = node.closest("[data-recipient-picker]");
  const option = node.querySelector("[data-recipient-option]");
  const order = picker.querySelector("[data-recipient-order]");
  let row = order
    .querySelector('input[value="' + CSS.escape(option.value) + '"]')
    ?.closest("li");
  if (option.checked && !row) {
    row = document.createElement("li");
    const id = document.createElement("input");
    id.type = "hidden";
    id.name = "user_id";
    id.value = option.value;
    const remove = document.createElement("button");
    remove.type = "button";
    remove.dataset.removeRecipient = "";
    remove.setAttribute("aria-label", "移除 " + option.dataset.label);
    remove.textContent = "×";
    row.append(id, document.createElement("span"), remove);
    if (picker.dataset.mode === "new") {
      const label = document.createElement("label");
      label.textContent = "素材序号";
      const number = document.createElement("input");
      number.type = "number";
      number.min = "1";
      number.required = true;
      number.name = "material_" + option.value;
      label.append(number);
      row.insertBefore(label, remove);
    }
    order.append(row);
  }
  const labels = [option.dataset.label];
  for (const group of node.querySelectorAll("[data-account-platform]")) {
    const accounts = [...group.querySelectorAll("input")];
    const available = accounts.filter((input) => !input.disabled);
    for (const input of accounts) {
      input.required = option.checked && !group.disabled && !input.disabled;
      if (!option.checked || input.disabled) input.checked = false;
    }
    if (!option.checked || group.disabled) continue;
    if (available.length === 1) available[0].checked = true;
    const handle = available.find((input) => input.checked)?.dataset.handle;
    labels.push(
      group.querySelector("legend").textContent +
        (handle ? " " + handle : "待选"),
    );
  }
  if (option.checked)
    row.querySelector("span").textContent = labels.join(" · ");
  else row?.remove();
}

function updateEligibility(picker) {
  const platform =
    picker.closest("form").querySelector('[name="platform"]:checked')?.value ||
    picker.dataset.platform ||
    "both";
  const removed = [];
  for (const node of picker.querySelectorAll("[data-recipient-node]")) {
    const option = node.querySelector("[data-recipient-option]");
    const { common, dy, xhs, label } = option.dataset;
    const reason =
      common ||
      [platform !== "xhs" && dy, platform !== "dy" && xhs]
        .filter(Boolean)
        .join("、");
    option.disabled = !!reason;
    node.querySelector("[data-reason]").textContent = reason;
    if (reason && option.checked) {
      option.checked = false;
      removed.push(label);
    }
    for (const group of node.querySelectorAll("[data-account-platform]")) {
      group.hidden =
        platform !== "both" && group.dataset.accountPlatform !== platform;
      group.disabled = !!reason || group.hidden;
    }
    syncRecipient(node);
  }
  filterRecipients(picker);
  const notice = picker.querySelector("[data-selection-change]");
  notice.hidden = !removed.length;
  notice.textContent = removed.length
    ? "已移除不符合当前平台条件的分发员：" + removed.join("、")
    : "";
}

document.addEventListener("input", (event) => {
  if (event.target.matches("[data-recipient-search]"))
    filterRecipients(event.target.closest("[data-recipient-picker]"));
});
document.addEventListener("change", (event) => {
  const input = event.target;
  const node = input.closest("[data-recipient-node]");
  if (node && input.matches("[data-recipient-option], [data-handle]")) {
    const option = node.querySelector("[data-recipient-option]");
    if (input !== option) option.checked = true;
    if (
      option.checked &&
      node.closest("[data-recipient-picker]").dataset.mode === "assign"
    ) {
      for (const other of node
        .closest("[data-recipient-picker]")
        .querySelectorAll("[data-recipient-option]:checked")) {
        if (other === option) continue;
        other.checked = false;
        syncRecipient(other.closest("[data-recipient-node]"));
      }
    }
    expand(node, option.checked);
    syncRecipient(node);
  } else if (input.name === "platform") {
    const picker = input.form?.querySelector("[data-recipient-picker]");
    if (picker) updateEligibility(picker);
  }
});
document.addEventListener("click", (event) => {
  const add = event.target.closest("[data-add-recipient-account]");
  if (add) {
    const node = add.closest("[data-recipient-node]");
    const clone = node.cloneNode(true);
    const option = clone.querySelector("[data-recipient-option]");
    const slot = option.value.split("@")[0] + "@" + crypto.randomUUID();
    option.value = slot;
    option.checked = false;
    for (const input of clone.querySelectorAll("[data-handle]")) {
      input.name =
        "account_" +
        slot +
        "_" +
        input.closest("fieldset").dataset.accountPlatform;
      input.checked = false;
    }
    const branch = clone.querySelector(".recipient-branches");
    branch.id = "recipient-accounts-" + slot;
    clone
      .querySelector("[data-recipient-toggle]")
      .setAttribute("aria-controls", branch.id);
    node.after(clone);
    updateEligibility(clone.closest("[data-recipient-picker]"));
    expand(clone, true);
    option.focus();
    return;
  }
  const toggle = event.target.closest("[data-recipient-toggle]");
  if (toggle)
    expand(
      toggle.closest("[data-recipient-node]"),
      toggle.getAttribute("aria-expanded") !== "true",
    );
  const remove = event.target.closest("[data-remove-recipient]");
  if (remove) {
    const picker = remove.closest("[data-recipient-picker]");
    const id = remove.closest("li").querySelector("input").value;
    const option = picker.querySelector(
      '[data-recipient-option][value="' + CSS.escape(id) + '"]',
    );
    option.checked = false;
    option.dispatchEvent(new Event("change", { bubbles: true }));
  }
  for (const opened of document.querySelectorAll(
    ".recipient-picker details[open]",
  )) {
    if (!opened.contains(event.target)) opened.open = false;
  }
});
document.addEventListener("keydown", (event) => {
  const opened = event.target.closest(".recipient-picker details[open]");
  if (opened && event.key === "Escape") {
    event.preventDefault();
    opened.open = false;
    opened.querySelector("summary").focus();
  }
});
document.addEventListener(
  "invalid",
  (event) => {
    if (!event.target.matches("[data-recipient-node] [data-handle]")) return;
    const node = event.target.closest("[data-recipient-node]");
    const picker = node.closest("[data-recipient-picker]");
    picker.querySelector("[data-recipient-search]").value = "";
    filterRecipients(picker);
    picker.querySelector("details").open = true;
    expand(node, true);
  },
  true,
);
function initializePickers(root) {
  for (const picker of root.querySelectorAll("[data-recipient-picker]"))
    updateEligibility(picker);
}
document.addEventListener("htmx:load", (event) =>
  initializePickers(event.detail.elt),
);
initializePickers(document);
