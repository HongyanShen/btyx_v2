const { request } = require("./request");
const { tokenKey, isCurrentSession, pendingSession } = require("./session");
let sequence = 0;

async function refreshBadge() {
  if (typeof wx === "undefined" || !wx.setTabBarBadge) return;
  const revision = ++sequence;
  await pendingSession();
  const token = wx.getStorageSync(tokenKey);
  if (!token) { wx.removeTabBarBadge({index: 3}); return; }
  try {
    const { count } = await request("/notifications/unread");
    if (revision !== sequence || !isCurrentSession(token)) return;
    if (count > 0) wx.setTabBarBadge({ index: 3, text: count > 99 ? "99+" : String(count) });
    else wx.removeTabBarBadge({ index: 3 });
  } catch { /* Refresh again when a tab becomes visible. */ }
}
module.exports = {refreshBadge};
