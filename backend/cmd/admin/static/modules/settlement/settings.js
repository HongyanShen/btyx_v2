document.addEventListener("change", ({ target }) => {
  if (!(target instanceof HTMLSelectElement)) return;
  if (target.matches("[data-prize-type]")) {
    const unit = target.closest("fieldset").querySelector('[name$="_unit"]');
    unit.readOnly = target.value === "cash";
    unit.value = unit.readOnly ? "元" : "个";
    const quantity = target
      .closest("fieldset")
      .querySelector('[name$="_quantity"]');
    target
      .closest("fieldset")
      .querySelector("[data-prize-value-label]").textContent = unit.readOnly
      ? "金额"
      : "数量";
    quantity.inputMode = unit.readOnly ? "decimal" : "numeric";
  }
  const form = target.closest("[data-distribution-settings]");
  if (!form) return;

  if (target.name === "settlement_frequency") {
    for (const field of form.querySelectorAll("[data-schedule-modes]")) {
      field.hidden = !field.dataset.scheduleModes
        .split(" ")
        .includes(target.value);
    }
  }
  if (target.name === "expiry_mode") {
    form.querySelector("[data-expiry-duration]").hidden =
      target.value !== "fixed_duration";
  }
});

document.addEventListener("submit", (event) => {
  if (event.target.matches("[data-confirm-delivery]")) {
    if (
      !window.confirm(
        "确认已发放：" + event.target.dataset.confirmDelivery + "？",
      )
    )
      event.preventDefault();
    return;
  }
  if (!event.target.matches("[data-month-publish]")) return;
  const month = event.target.elements.month.value;
  if (
    !window.confirm(
      "确认发布 " +
        month +
        " 的最终名次？现金将进入待结算，实物将进入待发放清单。",
    )
  )
    event.preventDefault();
});

document.addEventListener("input", ({ target }) => {
  if (!target.matches("[data-creator-search]")) return;
  const query = target.value.trim().toLowerCase();
  for (const row of target.form.querySelectorAll("[data-nominee]")) {
    row.hidden = !row.dataset.nominee.toLowerCase().includes(query);
  }
});

document.addEventListener("click", ({ target }) => {
  const button = target.closest(
    "[data-add-prize-tier], [data-remove-prize-tier]",
  );
  if (!button) return;

  const group = button.closest("[data-prize-group]");
  const mode = group.dataset.prizeGroup;
  const rows = group.querySelector("[data-prize-rows]");
  const count = group.querySelector('[name="' + mode + '_count"]');
  let added;
  if (button.matches("[data-add-prize-tier]")) {
    const prototype = rows.lastElementChild;
    added = prototype.cloneNode(true);
    const type = added.querySelector("[data-prize-type]");
    const unit = added.querySelector('[data-prize-field="unit"]');
    const quantity = added.querySelector('[data-prize-field="quantity"]');
    type.value = "cash";
    unit.value = "元";
    unit.readOnly = true;
    added.querySelector("[data-prize-value-label]").textContent = "金额";
    quantity.value = "";
    quantity.inputMode = "decimal";
    added.querySelector('[data-prize-field="name"]').value = "金额";
    const threshold = added.querySelector('[data-prize-field="threshold"]');
    if (threshold) threshold.value = "";
    rows.append(added);
  } else {
    if (rows.children.length < 2) return;
    button.closest("[data-prize-tier]").remove();
    group.querySelector("[data-add-prize-tier]").focus();
  }

  count.value = rows.children.length;
  Array.from(rows.children).forEach((row, position) => {
    const label =
      mode === "volume"
        ? "档位 " + (position + 1)
        : "第 " + (position + 1) + " 名";
    row.querySelector("legend").textContent = label;
    for (const field of row.querySelectorAll("[data-prize-field]")) {
      field.name = mode + position + "_" + field.dataset.prizeField;
    }
    const remove = row.querySelector("[data-remove-prize-tier]");
    remove.disabled = rows.children.length < 2;
    remove.setAttribute("aria-label", "移除" + label);
  });

  if (added) {
    added
      .querySelector(
        '[data-prize-field="threshold"], [data-prize-field="quantity"]',
      )
      .focus();
  }
});
