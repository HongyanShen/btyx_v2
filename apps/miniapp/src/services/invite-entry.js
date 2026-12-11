const landing = "pages/invite-entry/index";
const build = "0.1.18";
let entry = {};
let launch;
let awaitingPage = false;

function reference(query = {}) {
  return [query.invite, query.scene].find(value =>
    typeof value === "string" && /^(?:[A-Za-z0-9]{4}|[A-Za-z0-9]{27})$/.test(value)) || "";
}

function printable(code) {
  return code.length === 27 ? "legacy" : code || "-";
}

function headers(stage, state = entry) {
  const program = wx.getAccountInfoSync?.()?.miniProgram || {};
  return {
    "X-Mini-Build": build,
    "X-Mini-Env": program.envVersion || "unknown",
    "X-Invite-Stage": stage,
    "X-Invite-Share": state.share || "-",
    "X-Invite-Launch": printable(state.launch || ""),
    "X-Invite-App": printable(state.app || ""),
    "X-Invite-Enter": printable(state.enter || ""),
    "X-Invite-Page": printable(state.page || ""),
    "X-Invite-Pending": printable(state.pending || ""),
  };
}

function report(stage, state) {
  const fields = headers(stage, state);
  try {
    wx.getRealtimeLogManager?.()?.info?.("invite_trace", fields);
  } catch {
    // WeChat diagnostics are optional on older clients.
  }
  return fields;
}

function remember(query, source) {
  const code = reference(query);
  entry[source] = code;
  if (/^[a-f0-9]{12}$/.test(query?.share_id || "")) entry.share = query.share_id;
  if (code && !wx.getStorageSync("firstInvite")) wx.setStorageSync("firstInvite", code);
  entry.pending = wx.getStorageSync("firstInvite") || "";
  return code;
}

function open(options = {}, stage) {
  const current = wx.getEnterOptionsSync?.() || {};
  entry = {};
  const path = options.path || current.path || launch?.path || "";
  if (stage === "launch") launch = { query: options.query, path };
  const direct = remember(options.query, "app");
  if (launch && (!path || path === launch.path)) remember(launch.query, "launch");
  if (stage === "show") launch = undefined;
  if (!options.path || current.path === options.path) remember(current.query, "enter");
  const isLanding = path.replace(/^\//, "") === landing;
  awaitingPage = isLanding;
  if (isLanding || direct || entry.pending) report(stage);
  return isLanding;
}

function pageEntry(query) {
  const direct = remember(query, "page");
  report("page");
  const received = direct || entry.app || entry.enter || entry.launch;
  awaitingPage = awaitingPage && !received;
  return received;
}

function shareCard(code) {
  const share = Array.from({ length: 12 }, () => Math.floor(Math.random() * 16).toString(16)).join("");
  return {
    path: "/" + landing + "?invite=" + encodeURIComponent(code) + "&share_id=" + share,
    inviteHeaders: report("share", { share, pending: code }),
  };
}

module.exports = { open, pageEntry, headers, shareCard, waitingForPage: () => awaitingPage };
