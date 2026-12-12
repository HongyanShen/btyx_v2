const { CreativeWorkStatus } = require("./generated/enums");
const { formatFen } = require("./money");
const { beijingDateTime } = require("./task-progress");
const { platformLabels, mediaTypeLabel } = require("./labels");

function taskView(task) {
  const tiers = (task.tiers || []).map((tier) => ({
    ...tier,
    amount: formatFen(tier.reward_fen),
  }));
  const maxFen = tiers.reduce((max, { reward_fen: amount }) => {
    if (amount.length !== max.length) return amount.length > max.length ? amount : max;
    return amount > max ? amount : max;
  }, "0");
  return {
    ...task,
    tiers,
    hasRewardTiers: tiers.length > 0,
    maxFen,
    maxReward: formatFen(maxFen),
    baseAmount: formatFen(task.creation_fen),
    hasMaterials: Boolean(task.files?.length || task.material_note || task.material_url),
    rewardLabel: { dy: "仅抖音核算奖励", xhs: "仅小红书核算奖励", highest: "双平台取最高" }[task.reward_mode] || (task.combined_likes ? "两个平台点赞加起来对档" : "每个平台各自对档"),
    perPlatformReward: task.platforms.length > 1 && !task.reward_mode && !task.combined_likes,
    kind: mediaTypeLabel(task.media_type),
    platformNames: task.platforms.map((platform) => platformLabels[platform]).join(" + "),
    endsAt: beijingDateTime(task.ends_at),
    rewardAt: beijingDateTime(task.reward_at),
    difficultyLabel: { easy: "简单", medium: "中等", hard: "较难" }[task.difficulty] || "",
  };
}

function catalogCard(task, work, state = work && creativeWorkStatus(work), options = []) {
  return {
    id: task.id,
    redacted: !!task.redacted,
    title: task.title,
    kind: task.kind,
    requirements: task.requirements,
    copyText: task.redacted ? "" : task.copy_text,
    platformNames: task.platformNames,
    deadline: task.endsAt,
    baseAmount: task.baseAmount,
    maxReward: task.maxReward,
    hasRewardTiers: task.hasRewardTiers,
    perPlatformReward: task.perPlatformReward,
    claimReason: options?.find(option => option.disabled_reason && task.platforms.includes(option.platform) && !options.some(other => other.platform === option.platform && other.remaining > 0))?.disabled_reason || "",
    noAccount: task.platforms.some(platform => !options?.some(option => option.platform === platform && option.remaining > 0)),
    claim_limit: task.claim_limit,
    claimed: task.claimed,
    workId: work?.id || "",
    publishingHandles: task.platforms.map(platform => work?.publishing_handles?.[platform]).filter(Boolean).join(" / "),
    workLabel: state?.label || "",
    workButton: state?.button || "",
    url: "/subpackages/task/creative/index?" + (work ? "work=" + encodeURIComponent(work.id) : "task=" + encodeURIComponent(task.id)),
  };
}

function creativeWorkStatus(work, now = Date.now()) {
  if (work.earnings?.length && work.earnings.some(entry => entry.settlement_rejection) &&
      work.earnings.every(entry => entry.batch_id || entry.settlement_rejection || entry.amount_fen === "0")) {
    return { paid: false, label: "拒绝入账 · " + work.earnings.find(entry => entry.settlement_rejection).settlement_rejection, button: "查看记录" };
  }

  const deadline = work.task.ends_at;
  switch (work.status) {
    case CreativeWorkStatus.CreativeCancelled:
      return { label: "任务已放弃", button: "查看记录" };
    case CreativeWorkStatus.CreativeDraft:
      return { label: "已领取", button: "去交作品", actionable: true, deadline };
    case CreativeWorkStatus.CreativeRejected:
      return { label: "作品被驳回", button: "去修改", actionable: true, deadline };
    case CreativeWorkStatus.CreativeLinksReview:
    case CreativeWorkStatus.CreativeLinksRejected:
      if (work.status === CreativeWorkStatus.CreativeLinksRejected || work.links?.some(link => link.review_status === "rejected")) return { label: "发布链接待重交", button: "修改链接", actionable: true };
      return { label: "发布链接审核中", button: "查看进度" };
    case CreativeWorkStatus.CreativeApproved:
      return { label: "审核通过", button: "交发布链接", actionable: true, deadline };
    case CreativeWorkStatus.CreativePending:
      return { label: "作品审核中", button: "看审核进度" };
    case CreativeWorkStatus.CreativeLinked: {
      if (Array.isArray(work.task.tiers) && !work.task.tiers.length || work.task.tiers === null) {
        const paid = (work.earnings || []).some((entry) => !!entry.batch_id);
        return {paid, label: paid ? "已结算" : "创作费待结算", button: "查看进度"};
      }
      const beforeReward = now < Date.parse(work.task.reward_at);
      return { label: beforeReward ? "等待兑奖" : "点赞待核实", button: "查看进度" };
    }
    case CreativeWorkStatus.CreativeRewarded: {
      const paid = !!work.earnings?.length && work.earnings.every((entry) => entry.amount_fen === "0" || entry.batch_id);
      return { paid, label: paid ? "已结算" : "奖励待结算", button: "查看奖励" };
    }
    default:
      return { label: "状态未知", button: "查看记录" };
  }
}

module.exports = { taskView, catalogCard, creativeWorkStatus };
