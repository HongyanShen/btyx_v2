const { taskView } = require("../../../services/creative-catalog");
const { beijingDateTime } = require("../../../services/task-progress");

const { formatFen } = require("../../../services/money");
const { platformLabels } = require("../../../services/labels");

function compactLikes(likes) {
  if (likes >= 10000) return (likes / 10000) + "W";
  if (likes >= 1000) return (likes / 1000) + "K";
  return String(likes);
}

function rewardRows(work) {
  let rows = work.links.map((link) => ({ label: platformLabels[link.platform], likes: link.likes }));
  if (work.task.combined_likes && rows.length > 1) {
    rows = [{
      label: rows.map((row) => row.label).join(" + ") + " 合计",
      likes: rows.reduce((total, row) => total + row.likes, 0),
    }];
  }
  const tiers = [...work.task.tiers].reverse();
  return rows.map((row) => {
    const tier = tiers.find((tier) => row.likes >= tier.likes);
    return { ...row, awarded: !!tier, reward: tier ? "¥" + formatFen(tier.reward_fen) : "未达奖励档" };
  });
}

function taskBrief(task) {
  const ladder = task.tiers.map((tier, index, tiers) => {
    const next = tiers[index + 1];
    const upper = tier.upper_likes || next?.likes;
    const lower = compactLikes(tier.likes);
    const range = upper ? lower + " – " + compactLikes(upper) + (next ? "" : "+") : lower + " 起";
    return { ...tier, range };
  }).reverse();
  return {
    clipboardText: (task.topics || "").trim(),
    topics: [...new Set((task.topics || "").trim().split(/\s+/).filter(Boolean))],
    ideas: [...new Set((task.ideas || "").split(/[、\n]/).map((idea) => idea.trim()).filter(Boolean))],
    ladder,
    startsAt: beijingDateTime(task.starts_at),
    endsAt: beijingDateTime(task.ends_at),
    rewardAt: beijingDateTime(task.reward_at),
    rewardUntil: beijingDateTime(task.reward_until),
  };
}

module.exports = { taskView, taskBrief, rewardRows };
