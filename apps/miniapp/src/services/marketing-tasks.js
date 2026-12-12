const { request } = require("./request");
const { isCurrentSession, pendingSession, tokenKey } = require("./session");
const { formatFen } = require("./money");
const { assignmentLabels, sourceLabels, platformLabels, mediaTypeLabel } = require("./labels");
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

function distributionPreviews(groups = []) {
  return groups.filter(group => group.redacted).map(distributionCard);
}

function distributionCard(group) {
  return {
    id: group.batch_id || group.id,
    ...(group.task_code ? { taskCode: group.task_code } : {}),
    title: group.title || "分发任务",
    price: formatFen(group.price_fen),
    platformNames: (group.platforms || []).map(platform => platformLabels[platform]).join(" + "),
    remaining: group.remaining,
    deadline: group.deadline || "",
    kind: mediaTypeLabel(group.media_type),
    url: "/subpackages/task/today/index?task=" + encodeURIComponent(group.id) + (group.batch_id ? "&batch=" + encodeURIComponent(group.batch_id) : ""),
  };
}

function loadGroupPage({ after, groupID, batchID, previewFileID, home, homeAfter } = {}) {
  const data = groupID ? { task_id: groupID } : { group_page: "1" };
  if (after) data.after = after;
  if (home) { data.home = "1"; data.batch_cards = "1"; }
  if (batchID) data.batch_id = batchID;
  if (homeAfter) data.home_after = homeAfter;
  if (groupID && previewFileID) data.preview_file_id = previewFileID;
  return request("/tasks/today", { data });
}

async function loadMarketingTasks({ includeCreative = false, groupID, batchID, home = false } = {}) {
  await pendingSession();
  const token = wx.getStorageSync(tokenKey);
  if (!token) {
    return { user: null, today: null, hasContent: false };
  }

  let creativeError = "";
  const [user, availability, assignments, creativeCatalog] = await Promise.all([
    request("/me"),
    loadGroupPage({ groupID, batchID, home }),
    request("/assignments"),
    includeCreative ? request("/creative/catalog").catch((error) => {
      creativeError = error.message;
      return null;
    }) : null,
  ]);
  if (!isCurrentSession(token)) throw new Error("登录状态已变化，请重新加载");

  const today = todaysAssignment(assignments);
  const dailyLimit = availability.daily_limit ?? 1;
  const used = availability.used ?? (today ? 1 : 0);
  const allowMixedClaims = availability.allow_mixed_claims !== false;
  const options = availability.account_options || [];
  const unavailable = options.length > 0 && options.every(option => option.remaining === 0);
  const claimReason = unavailable ? options.find(option => option.disabled_reason)?.disabled_reason || "" : "";

  return {
    user,
    ...(includeCreative ? { assignments, creativeCatalog, creativeError } : {}),
    today: today ? presentAssignment(today) : null,
    groups: availability.groups || [],
    nextCursor: availability.next_group_cursor || "",
    homeGroups: availability.home_groups || [],
    homeCursor: availability.home_cursor || "",
    accountOptions: availability.account_options || [],
    nextPlatforms: availability.next_platforms || [],
    dailyLimit,
    used,
    allowMixedClaims,
    distributionBlocked: unavailable && !allowMixedClaims && options.every(option => option.disabled_reason?.includes("已领创作任务")),
    claimReason: availability.claim_unavailable_reason || claimReason,
    recommendedGroup: availability.recommended_group_id ? { id: availability.recommended_group_id, title: availability.recommended_title, price: formatFen(availability.recommended_price_fen) } : null,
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
  distributionCard,
  distributionPreviews,
  taskSnapshotMaxAgeMs,
  rememberClaimedAssignment,
  takeClaimedAssignment,
  marketingBusinessDate,
  todaysAssignment,
  loadMarketingTasks,
  loadGroupPage,
  presentAssignment,
};
