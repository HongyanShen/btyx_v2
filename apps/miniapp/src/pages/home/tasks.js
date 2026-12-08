const { catalogCard, creativeWorkStatus, taskView } = require("../../services/creative-catalog");
const { marketingTaskStatus } = require("../../services/marketing-task-status");
const { AssignmentStatus, TaskStep } = require("../../services/generated/enums");

function priority(a, b) {
  const dateA = Date.parse(a.deadline) || Infinity;
  const dateB = Date.parse(b.deadline) || Infinity;
  return Number(!!a.paid) - Number(!!b.paid) || Number(!!b.actionable) - Number(!!a.actionable) ||
    (dateA === dateB ? 0 : dateA - dateB);
}

const ended = new Set([
  AssignmentStatus.AssignmentSettled, AssignmentStatus.AssignmentExpired,
  AssignmentStatus.AssignmentRevoked, AssignmentStatus.AssignmentNotPayable,
]);

function distributionRow(task) {
  const { message, button, section } = marketingTaskStatus(task);
  const linksIncomplete = task.status === AssignmentStatus.AssignmentPendingReview &&
    !task.steps?.some((step) => step.key === TaskStep.StepLinks && step.done);
  return {
    id: task.id, title: task.title || "今日营销分发", message, button,
    actionable: !!section || linksIncomplete || task.status === AssignmentStatus.AssignmentInProgress ||
      task.status === AssignmentStatus.AssignmentRejected,
    deadline: section ? task.playback_deadline : task.expires_at,
    url: "/subpackages/task/detail/index?id=" + encodeURIComponent(task.id) + (section ? "&section=" + section : ""),
  };
}

function homeTasks(assignments = [], catalog) {
  const history = catalog?.mine || [];
  const works = history.filter((work) => work.status !== "cancelled").map((work) => {
    const state = creativeWorkStatus(work);
    const card = catalogCard(taskView(work.task), work, state);
    card.url += "&focus=action";
    return { ...state, id: work.id, title: card.title, message: state.label, url: card.url, card };
  }).sort(priority);
  const claimed = works.map((work) => work.card);
  const owned = new Set(history.map((work) => work.task.id));
  const available = catalog?.online
    ? catalog.tasks.filter((task) => !owned.has(task.id)).map((task) => catalogCard(taskView(task), null, null, catalog.account_options))
    : [];
  const groups = [
    { kind: "creative", label: "创作任务", rows: works.filter((work) => !work.paid).map(({ card, ...row }) => row) },
    { kind: "distribution", label: "分发任务", rows: assignments.filter((task) => !ended.has(task.status)).map(distributionRow).sort(priority) },
  ].filter((group) => group.rows.length).sort((a, b) => priority(a.rows[0], b.rows[0]));
  return { claimed, available, groups };
}

module.exports = { homeTasks };
