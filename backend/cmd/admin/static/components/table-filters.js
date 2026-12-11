const initialized = new WeakSet();

function setParameter(params, name, value) {
  if (value) params.set(name, value);
  else params.delete(name);
}

function positionPanel(panel, button) {
  const anchor = button.getBoundingClientRect();
  const width = panel.offsetWidth;
  const height = panel.offsetHeight;
  const pad = 8;
  const top =
    anchor.bottom + pad + height <= window.innerHeight
      ? anchor.bottom + pad
      : anchor.top - height - pad;
  panel.style.left =
    Math.max(pad, Math.min(anchor.left, window.innerWidth - width - pad)) +
    "px";
  panel.style.top =
    Math.max(pad, Math.min(top, window.innerHeight - height - pad)) + "px";
}

function filterChoices(panel) {
  const search = panel.querySelector("[data-filter-search]");
  const text = search?.value.trim().toLocaleLowerCase() || "";
  let visible = 0;
  for (const group of panel.querySelectorAll("[data-filter-group]")) {
    let count = 0;
    for (const option of group.querySelectorAll(".tf-option")) {
      const match = (option.textContent + " " + option.dataset.search)
        .toLocaleLowerCase()
        .includes(text);
      option.hidden = !match;
      if (match) count++;
    }
    group.hidden = count === 0;
    visible += count;
  }
  const empty = panel.querySelector("[data-filter-no-matches]");
  if (empty) empty.hidden = visible !== 0;
}

function syncDates(panel) {
  const from = panel.querySelector("[name=from]");
  if (!from) return;
  const to = panel.querySelector("[name=to]");
  const op = panel.querySelector("[data-filter-op]").value;
  from.disabled = from.parentElement.hidden = op === "to";
  to.disabled = to.parentElement.hidden = op === "from";
  from.max = to.disabled ? "" : to.value;
  to.min = from.disabled ? "" : from.value;
}

function updateCaption(panel) {
  const boxes = [...panel.querySelectorAll("input[type=checkbox]:checked")];
  const selected = boxes.map((box) => {
    const group = box.closest("[data-filter-group]").querySelector("strong");
    const name = box.closest("label").textContent.trim();
    return group ? group.textContent + " · " + name : name;
  });
  const dates = [...panel.querySelectorAll("input[type=date]:enabled")]
    .map((input) => input.value)
    .filter(Boolean);
  const caption = panel.querySelector("[data-filter-caption]");
  caption.textContent = selected.length
    ? "调整选项"
    : dates.join(" 至 ") || "请选择";
  caption.parentElement.title = selected.join("、") || caption.textContent;
  const list = panel.querySelector("[data-filter-tags]");
  if (!list) return;
  list.parentElement.hidden = !boxes.length;
  panel.querySelector("[data-filter-count]").textContent =
    "已选 " + boxes.length + " 项";
  list.replaceChildren(
    ...boxes.map((box, index) => {
      const tag = document.createElement("span");
      tag.className = "tf-tag";
      const name = document.createElement("span");
      name.className = "tf-tag-name";
      name.textContent = selected[index];
      const remove = document.createElement("button");
      remove.type = "button";
      remove.setAttribute("aria-label", "移除" + selected[index]);
      remove.textContent = "×";
      remove.addEventListener("click", () => {
        box.checked = false;
        box.dispatchEvent(new Event("change", { bubbles: true }));
        const remaining = list.querySelectorAll("button");
        (
          remaining[index] ||
          remaining[index - 1] ||
          caption.parentElement
        ).focus();
      });
      tag.append(name, remove);
      return tag;
    }),
  );
}

function expandValues(panel, expanded) {
  panel.querySelector(".tf-values").hidden = !expanded;
  panel
    .querySelector("[data-filter-pick]")
    .setAttribute("aria-expanded", String(expanded));
}

export function initTableFilters(workspace, rememberFilters) {
  const summary = workspace?.querySelector("[data-table-filters]");
  if (!summary || initialized.has(summary)) return;
  initialized.add(summary);
  const scope = summary.closest("[data-filter-table]");
  const panels = Array.from(scope.querySelectorAll("[data-filter-key]"));
  const applied = new URLSearchParams(summary.dataset.applied);
  const path = summary.dataset.path;
  const storageKey =
    "admin.table-filters.v1:" + summary.dataset.account + ":" + path;
  const keys = new Set(
    panels.flatMap((panel) =>
      panel.querySelector("[name=from]")
        ? ["from", "to"]
        : [panel.dataset.filterKey, "not_" + panel.dataset.filterKey],
    ),
  );
  // A shared unfiltered view must override the recipient's remembered filters.
  const address = (params) => path + "?" + (params.toString() || "view=all");

  // Store only validated filter fields, independent of page, drawer, or audit actions.
  if (summary.dataset.explicit === "false") {
    let remembered;
    try {
      remembered = localStorage.getItem(storageKey);
    } catch {}
    const saved = new URLSearchParams(remembered || "");
    for (const name of Array.from(saved.keys()))
      if (!keys.has(name)) saved.delete(name);
    if (saved.size && saved.toString() !== applied.toString()) {
      location.replace(address(saved));
      return;
    }
    history.replaceState(history.state, "", address(applied));
  }
  function remember(params) {
    try {
      localStorage.setItem(storageKey, params.toString());
    } catch {}
  }
  if (rememberFilters) remember(applied);
  function navigate(params) {
    remember(params);
    location.assign(address(params));
  }

  const panelFor = (key) =>
    panels.find((panel) => panel.dataset.filterKey === key);
  function apply(panel, clear) {
    const next = new URLSearchParams(applied);
    const key = panel.dataset.filterKey;
    if (panel.querySelector("[name=from]")) {
      for (const field of panel.querySelectorAll("input[type=date]")) {
        setParameter(
          next,
          field.name,
          clear || field.disabled ? "" : field.value,
        );
      }
    } else {
      const exclude =
        panel.querySelector("[data-filter-op]").value === "not_in";
      const values = clear
        ? []
        : [...panel.querySelectorAll("input:checked")].map((box) => box.value);
      next.delete(key);
      next.delete("not_" + key);
      if (!values.length) setParameter(next, key, panel.dataset.empty);
      for (const value of values)
        next.append(exclude ? "not_" + key : key, value);
      const child = panels.find((item) => item.dataset.parent === key);
      if (child && values.length) {
        for (const box of child.querySelectorAll("input[type=checkbox]")) {
          if (values.includes(box.dataset.parentValue) === exclude) {
            next.delete(child.dataset.filterKey, box.value);
            next.delete("not_" + child.dataset.filterKey, box.value);
          }
        }
      }
    }
    navigate(next);
  }

  let anchor;
  function openPanel(panel) {
    panel.querySelector("form").reset();
    syncDates(panel);
    filterChoices(panel);
    updateCaption(panel);
    expandValues(panel, false);
    panel.showModal();
    positionPanel(panel, anchor);
  }
  scope.addEventListener("click", (event) => {
    const button = event.target.closest("button");
    if (!button) return;
    if (button.hasAttribute("data-edit-filter")) {
      anchor = button;
      openPanel(panelFor(button.dataset.editFilter));
    } else if (button.hasAttribute("data-filter-pick")) {
      const panel = button.closest("dialog");
      expandValues(panel, panel.querySelector(".tf-values").hidden);
      positionPanel(panel, anchor);
    } else if (button.hasAttribute("data-close-filter")) {
      button.closest("dialog").close();
    } else if (button.hasAttribute("data-clear-filter")) {
      apply(panelFor(button.dataset.clearFilter), true);
    } else if (button.hasAttribute("data-clear-all")) {
      const next = new URLSearchParams();
      for (const panel of panels) {
        if (panel.dataset.empty)
          next.set(panel.dataset.filterKey, panel.dataset.empty);
      }
      navigate(next);
    }
  });
  for (const panel of panels) {
    panel.addEventListener("input", (event) => {
      if (event.target.matches("[data-filter-search]")) filterChoices(panel);
      if (
        event.target.type === "date" ||
        event.target.matches("[data-filter-op]")
      )
        syncDates(panel);
    });
    panel.addEventListener("change", () => {
      syncDates(panel);
      updateCaption(panel);
      if (panel.open) positionPanel(panel, anchor);
    });
    panel.addEventListener("submit", (event) => {
      event.preventDefault();
      apply(panel, false);
    });
    panel.addEventListener("click", (event) => {
      if (event.target !== panel) return;
      const box = panel.getBoundingClientRect();
      if (
        event.clientX < box.left ||
        event.clientX > box.right ||
        event.clientY < box.top ||
        event.clientY > box.bottom
      )
        panel.close();
    });
  }
  for (const button of scope.querySelectorAll(
    "[data-edit-filter], [data-clear-filter], [data-clear-all]",
  )) {
    button.disabled = false;
  }
}
