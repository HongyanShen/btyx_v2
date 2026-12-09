document.addEventListener("change", ({ target }) => {
  if (!(target instanceof HTMLSelectElement)) return;
  if (target.name === "commission_mode") {
    for (const field of target.form.querySelectorAll(
      "[data-commission-mode]",
    )) {
      field.hidden = field.dataset.commissionMode !== target.value;
    }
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
  if (!event.target.matches("[data-month-publish]")) return;
  const month = event.target.elements.month.value;
  if (
    !window.confirm(
      "确认发布 " + month + " 的最终名次，并将所有达标奖励计入可提现余额？",
    )
  )
    event.preventDefault();
});
