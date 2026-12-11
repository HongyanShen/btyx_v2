const { catalogCard, creativeWorkStatus, taskView } = require("../../services/creative-catalog");
const { accountReason } = require("./recommendations");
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
    return { ...state, id: work.id, date: work.created_at || work.business_date, title: card.title, message: state.label, url: card.url };
  }).sort(priority);
  const hidden = new Set(history.filter(work =>
    work.status === "cancelled" || !creativeWorkStatus(work).paid
  ).map(work => work.task.id));
  const available = catalog?.online
    ? catalog.tasks.filter(task => !hidden.has(task.id)).map(task => {
        const options = task.account_options || catalog.account_options || [];
        const card = catalogCard(taskView(task), null, null, options);
        return { ...card, claimReason: accountReason(task.platforms, options), listedAt: task.listed_at, feedKey: "creative-" + task.id };
      })
    : [];
  const distribution = assignments
    .filter(task => task.status === AssignmentStatus.AssignmentSettled || !ended.has(task.status))
    .map(task => ({ ...distributionRow(task), date: task.date, status: task.status, kindLabel: "分发任务" }));
  const groups = [
    { kind: "creative", label: "创作任务", rows: works.filter(work => !work.paid) },
    { kind: "distribution", label: "分发任务", rows: distribution.filter(row => row.status !== AssignmentStatus.AssignmentSettled).sort(priority) },
  ].filter(group => group.rows.length).sort((a, b) => priority(a.rows[0], b.rows[0]));
  const recent = [
    ...distribution,
    ...works.map(work => ({ ...work, kindLabel: "创作任务" })),
  ].sort((a, b) => (b.date || "").localeCompare(a.date || "")).slice(0, 3);
  return { available, groups, recent };
}

module.exports = { homeTasks };
