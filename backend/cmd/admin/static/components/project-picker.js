import { post } from "../api/client.js";

function toggle(picker, open) {
  picker.querySelector(".project-menu").hidden = !open;
  picker
    .querySelector("[data-project-toggle]")
    .setAttribute("aria-expanded", String(open));
}
function select(picker, name) {
  const value = picker.querySelector('[name="project"]');
  value.value = name;
  value.dispatchEvent(new Event("change", { bubbles: true }));
  const button = picker.querySelector("[data-project-toggle]");
  button.querySelector("span").textContent = name || "选择项目";
  button.focus();
  toggle(picker, false);
}
async function add(picker) {
  const input = picker.querySelector(".project-add input");
  const error = picker.querySelector('[role="alert"]');
  const button = picker.querySelector("[data-project-add]");
  if (button.disabled) return;
  error.hidden = true;
  const name = input.value.trim();
  if (!name) {
    error.textContent = "请输入项目名称";
    error.hidden = false;
    input.focus();
    return;
  }
  button.disabled = true;
  try {
    const saved = await post("/task-projects", { name });
    const options = picker.querySelector(".project-options");
    if (
      ![...options.children].some((option) => option.textContent === saved.name)
    ) {
      const option = document.createElement("button");
      option.type = "button";
      option.dataset.projectOption = "";
      option.textContent = saved.name;
      options.append(option);
    }
    input.value = "";
    select(picker, saved.name);
  } catch (reason) {
    error.textContent = reason.message;
    error.hidden = false;
  } finally {
    button.disabled = false;
  }
}
document.addEventListener("click", (event) => {
  const picker = event.target.closest("[data-project-picker]");
  for (const menu of document.querySelectorAll(".project-menu:not([hidden])")) {
    if (menu.parentElement !== picker) toggle(menu.parentElement, false);
  }
  if (!picker) return;
  if (event.target.closest("[data-project-toggle]"))
    toggle(picker, picker.querySelector(".project-menu").hidden);
  if (event.target.closest("[data-project-option]"))
    select(picker, event.target.closest("[data-project-option]").textContent);
  if (event.target.closest("[data-project-add]")) void add(picker);
});
document.addEventListener("keydown", (event) => {
  const picker = event.target.closest("[data-project-picker]");
  if (!picker || picker.querySelector(".project-menu").hidden) return;
  if (event.key === "Enter" && event.target.matches(".project-add input")) {
    event.preventDefault();
    void add(picker);
  }
  if (event.key === "Escape") {
    event.preventDefault();
    toggle(picker, false);
    picker.querySelector("[data-project-toggle]").focus();
  }
});
document.addEventListener("reset", (event) => {
  const picker = event.target.querySelector("[data-project-picker]");
  if (!picker) return;
  picker.querySelector("[name=project]").value = "";
  picker.querySelector("[data-project-toggle] span").textContent = "选择项目";
  picker.querySelector('[role="alert"]').hidden = true;
  toggle(picker, false);
});
