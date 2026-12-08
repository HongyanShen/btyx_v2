document.addEventListener("change", (event) => {
  const project = event.target;
  if (!project.matches("[data-statistics-project]")) return;
  const task = project.form.elements.task;
  task.value = "";
  task.disabled = !project.value;
  for (const option of task.querySelectorAll("[data-project]")) {
    option.disabled = option.hidden = option.dataset.project !== project.value;
  }
});
