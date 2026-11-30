const { addUnsignedFen, formatFen } = require("./money");
const { beijingDateTime } = require("./task-progress");
const { platformLabels } = require("./labels");
const { FileMediaType } = require("./generated/enums");

function taskView(task) {
  const tiers = (task.tiers || []).map((tier) => ({
    ...tier,
    amount: formatFen(tier.reward_fen),
  }));
  const maxFen = tiers.reduce((max, { reward_fen: amount }) => {
    if (amount.length !== max.length) return amount.length > max.length ? amount : max;
    return amount > max ? amount : max;
  }, "0");
  const baseFen = task.platforms.reduce(
    (total) => addUnsignedFen(total, task.publish_fen),
    task.creation_fen,
  );
  return {
    ...task,
    tiers,
    maxFen,
    maxReward: formatFen(maxFen),
    baseAmount: formatFen(baseFen),
    perPlatformReward: task.platforms.length > 1 && !task.combined_likes,
    fee: formatFen(task.creation_fen),
    rate: formatFen(task.publish_fen),
    kind: task.media_type === FileMediaType.FileMP4 ? "视频" : "图文",
    platformNames: task.platforms.map((platform) => platformLabels[platform]).join(" + "),
    end: beijingDateTime(task.ends_at).slice(0, 10),
    difficultyLabel: { easy: "简单", medium: "中等", hard: "较难" }[task.difficulty] || "",
  };
}

function catalogCard(task, work, state = work && creativeWorkStatus(work)) {
  return {
    id: task.id,
    title: task.title,
    kind: task.kind,
    requirements: task.requirements,
    platformNames: task.platformNames,
    deadline: task.end.slice(5),
    baseAmount: task.baseAmount,
    maxReward: task.maxReward,
    perPlatformReward: task.perPlatformReward,
    workId: work?.id || "",
    workLabel: state?.label || "",
    workButton: state?.button || "",
    url: "/subpackages/task/creative/index?" + (work ? "work=" + encodeURIComponent(work.id) : "task=" + encodeURIComponent(task.id)),
  };
}

function creativeWorkStatus(work, now = Date.now()) {
  const deadline = work.task.ends_at;
  switch (work.status) {
    case "draft":
      return { label: "已领取", button: "去交作品", actionable: true, deadline };
    case "rejected":
      return { label: "作品被驳回", button: "去修改", actionable: true, deadline };
    case "approved":
      return { label: "审核通过", button: "交发布链接", actionable: true, deadline };
    case "pending":
      return { label: "作品审核中", button: "看审核进度" };
    case "linked": {
      const pending = (work.links || []).filter((link) => link.reason || !link.screenshot);
      const beforeReward = now < Date.parse(work.task.reward_at);
      const pastDeadline = now > Date.parse(work.task.reward_until);
      if (pending.length && !beforeReward && (!pastDeadline || pending.some((link) => link.reason))) {
        return { label: "待补点赞截图", button: "交点赞截图", actionable: true, deadline: work.task.reward_until };
      }
      return { label: beforeReward ? "等待兑奖" : "点赞待核实", button: "查看进度" };
    }
    case "rewarded": {
      const paid = (work.earnings || []).every((entry) => entry.amount_fen === "0" || entry.batch_id);
      return { paid, label: paid ? "已结算" : "奖励待结算", button: "查看奖励" };
    }
    default:
      return { label: "已领取", button: "查看进度" };
  }
}

module.exports = { taskView, catalogCard, creativeWorkStatus };
