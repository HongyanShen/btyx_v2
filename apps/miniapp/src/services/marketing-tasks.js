const { request } = require("./request");
const { isCurrentSession, pendingSession, tokenKey } = require("./session");
const { formatFen } = require("./money");
const { assignmentLabels, sourceLabels } = require("./labels");
const { AssignmentStatus } = require("./generated/enums");

const taskSnapshotMaxAgeMs = 30000;
let claimedAssignment;

function rememberClaimedAssignment(assignment, token) {
  claimedAssignment = { assignment, token, time: Date.now() };
}

function takeClaimedAssignment(id) {
  const claim = claimedAssignment;
  claimedAssignment = undefined;
  if (
    claim &&
    claim.assignment.id === id &&
    Date.now() - claim.time < taskSnapshotMaxAgeMs &&
    isCurrentSession(claim.token)
  ) {
    return claim.assignment;
  }
}

function marketingBusinessDate(now = Date.now()) {
  return new Date(now + 8 * 60 * 60 * 1000).toISOString().slice(0, 10);
}

function todaysAssignment(assignments, now = Date.now()) {
  const today = marketingBusinessDate(now);
  return assignments.find(
    (assignment) =>
      assignment.date === today &&
      assignment.status !== AssignmentStatus.AssignmentRevoked,
  );
}

async function loadMarketingTasks({ includeCreative = false } = {}) {
  await pendingSession();
  const token = wx.getStorageSync(tokenKey);
  if (!token) {
    return { user: null, today: null, hasContent: false };
  }

  let creativeError = "";
  const [user, availability, assignments, creativeCatalog] = await Promise.all([
    request("/me"),
    request("/tasks/today"),
    request("/assignments"),
    includeCreative ? request("/creative/catalog").catch((error) => {
      creativeError = error.message;
      return null;
    }) : null,
  ]);
  if (!isCurrentSession(token)) throw new Error("登录状态已变化，请重新加载");

  const today = todaysAssignment(assignments);
  const dailyLimit = availability.daily_limit || 1;
  const used = availability.used ?? (today ? 1 : 0);
  const allowMixedClaims = availability.allow_mixed_claims !== false;
  const claimedCreativeToday = !!availability.claimed_creative_today;

  return {
    user,
    ...(includeCreative ? { assignments, creativeCatalog, creativeError } : {}),
    today: today ? presentAssignment(today) : null,
    accountOptions: availability.account_options || [],
    nextPlatforms: availability.next_platforms || [],
    dailyLimit,
    used,
    allowMixedClaims,
    distributionBlocked: !allowMixedClaims && claimedCreativeToday,
    creativeOnline: !!availability.creative_online,
    creativeLimit: availability.creative_limit || 1,
    hasContent: availability.has_content,
    priceFen: availability.price_fen,
    settlementLabel: availability.settlement_label,
  };
}

function presentAssignment(assignment) {
  return {
    ...assignment,
    price: formatFen(assignment.price_fen),
    statusLabel: assignmentLabels[assignment.status],
    sourceLabel: sourceLabels[assignment.source],
  };
}

module.exports = {
  taskSnapshotMaxAgeMs,
  rememberClaimedAssignment,
  takeClaimedAssignment,
  marketingBusinessDate,
  todaysAssignment,
  loadMarketingTasks,
  presentAssignment,
};
