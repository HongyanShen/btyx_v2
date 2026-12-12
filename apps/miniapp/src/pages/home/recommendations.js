const { distributionCard } = require("../../services/marketing-tasks");
const { platformLabels } = require("../../services/labels");

const pageSize = 10;

const buttonReasons = new Map([
  ["该任务已全部领取", "已领完"],
  ["该任务领取名额已满", "名额已满"],
  ["所需平台没有可用名额", "暂无可用名额"],
  ["今日已无领取名额", "今日名额已用完"],
  ["缺少抖音发布账号", "缺抖音账号"],
  ["缺少小红书发布账号", "缺小红书账号"],
  ["账号已暂停领取", "账号已暂停"],
  ["需报名审核通过", "需通过报名"],
  ["待确认分发协议", "待确认协议"],
  ["该账号已经领取过此任务", "已领过此任务"],
  ["该发布账号不能重领已放弃的素材", "放弃后不可重领"],
  ["该发布账号今天已领创作任务，不能再领分发任务", "今日已领创作"],
  ["该发布账号今天已领分发任务，不能再领创作任务", "今日已领分发"],
]);

function buttonReason(reason) {
  if (!reason) return "";
  if (reason.startsWith("账号审核未通过")) return "账号审核未过";
  if (/^已取消.+次任务，今日不可再领$/.test(reason)) return "放弃次数达限";
  return buttonReasons.get(reason) || reason;
}

function accountReason(platforms, options) {
  for (const platform of platforms || []) {
    const accounts = options.filter(option => option.platform === platform);
    if (!accounts.length) return "缺少" + platformLabels[platform] + "发布账号";
    if (accounts.every(option => option.remaining <= 0)) {
      return accounts.find(option => option.disabled_reason)?.disabled_reason || "今日已无领取名额";
    }
  }
  return "";
}

function memberClaimReason(user) {
  if (user?.blocked) return "账号已暂停领取";
  if (user && user.status !== "approved") return "需报名审核通过";
  return user?.consented ? "" : "待确认分发协议";
}

function distributionCards(groups, options, memberReason) {
  return groups.map(group => ({
    ...distributionCard(group),
    distribution: true,
    feedKey: "distribution-" + group.id,
    listedAt: group.listed_at,
    unlocked: !group.redacted,
    matched: !group.redacted && group.matched,
    reason: memberReason || (group.remaining === 0 ? "该任务已全部领取" : group.unavailable_reason || accountReason(group.platforms, options)),
  }));
}

function newestFirst(a, b) {
  const order = (Date.parse(b.listedAt) || 0) - (Date.parse(a.listedAt) || 0);
  if (order) return order;
  const fraction = stamp => (stamp?.match(/\.(\d+)/)?.[1] || "").padEnd(9, "0");
  const aFraction = fraction(a.listedAt);
  const bFraction = fraction(b.listedAt);
  if (aFraction !== bFraction) return aFraction < bFraction ? 1 : -1;
  if (a.feedKey === b.feedKey) return 0;
  return a.feedKey < b.feedKey ? 1 : -1;
}

function feedPage(feed) {
  const ordered = [...feed.distribution.values(), ...feed.creative].sort(newestFirst);
  return {
    recommendations: ordered.slice(0, feed.limit).map(card => ({
      ...card,
      reasonLabel: buttonReason(card.reason),
    })),
    moreRecommendations: !!feed.cursor || ordered.length > feed.limit,
    showRecent: !feed.cursor && ordered.every(card => card.reason),
  };
}

module.exports = { memberClaimReason, buttonReason, accountReason, distributionCards, feedPage, pageSize };
