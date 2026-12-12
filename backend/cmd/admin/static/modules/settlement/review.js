function cents(value) {
  if (!/^\d+(?:\.\d{1,2})?$/.test(value)) return null;
  const [whole, fraction = ""] = value.split(".");
  return BigInt(whole + fraction.padEnd(2, "0"));
}

function updateReview(event) {
  const form = event.target.closest("[data-settlement-review]");
  if (!form) return;
  let total = 0n;
  let count = 0;
  let rejected = 0;
  let deferred = 0;
  for (const row of form.querySelectorAll("[data-review-row]")) {
    const select = row.querySelector("select");
    const check = row.querySelector('[type="checkbox"]');
    const amount = row.querySelector("[data-original]");
    const reason = row.querySelector('[name^="reason."]');
    const reject = select.value === "reject";
    if (reject) {
      check.checked = false;
      amount.value = amount.dataset.original;
    }
    check.disabled = reject;
    amount.readOnly = reject;
    if (event.target === amount && !reject) check.checked = true;
    reason.required =
      reject ||
      (check.checked && cents(amount.value) !== cents(amount.dataset.original));
    if (reject) rejected++;
    else if (check.checked) {
      count++;
      total += cents(amount.value) ?? 0n;
    } else deferred++;
  }
  const sum =
    (total / 100n).toString() +
    "." +
    (total % 100n).toString().padStart(2, "0");
  form.querySelector("[data-review-summary]").textContent =
    `入账 ${count} 条，共 ¥${sum}；拒绝 ${rejected} 条；顺延 ${deferred} 条。`;
}

document.addEventListener("input", updateReview);
document.addEventListener("change", updateReview);

document.addEventListener("htmx:afterSwap", (event) => {
  const form = event.detail.target?.querySelector("[data-settlement-review]");
  if (form) updateReview({ target: form });
});
