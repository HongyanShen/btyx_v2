const { distributionCard } = require("../../services/marketing-tasks");
const { platformLabels } = require("../../services/labels");

const pageSize = 10;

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

function distributionCards(groups, options, memberReason) {
  return groups.map(group => ({
    ...distributionCard(group),
    distribution: true,
    feedKey: "distribution-" + group.id,
    listedAt: group.listed_at,
    unlocked: !group.redacted,
    matched: !group.redacted && group.matched,
    reason: group.remaining === 0 ? "今日已无领取名额" : !group.redacted ? memberReason || accountReason(group.platforms, options) : "",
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
    recommendations: ordered.slice(0, feed.limit),
    moreRecommendations: !!feed.cursor || ordered.length > feed.limit,
    showRecent: !feed.cursor && ordered.every(card => card.reason),
  };
}

module.exports = { accountReason, distributionCards, feedPage, pageSize };
