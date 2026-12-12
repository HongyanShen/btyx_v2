const { sendRequest } = require("./http");
const config = require("./config");
const inviteEntry = require("./invite-entry");

const { tokenKey, memberKey } = config;
let loginPromise;
let startupPromise;
let renewal;
const memberListeners = new Set();
let watermarkProfile;

function setWatermarkProfile(member, token) {
  if (!member?.id || !token || wx.getStorageSync(tokenKey) !== token) return;
  const enrolled = member.status === "approved" || member.status === "pending";
  const nickname = (enrolled || member.identity_verified ? member.name : member.nickname) || "";
  let phone = member.contact_phone;
  if (enrolled) {
    phone = member.enrollment_contact_phone;
  } else if (!member.identity_verified) {
    phone = member.verified_phone || member.contact_phone;
  }
  const suffix = phone?.match(/[0-9]{4}$/)?.[0] || "";
  if (watermarkProfile?.token === token && watermarkProfile.nickname === nickname && watermarkProfile.suffix === suffix) return;
  watermarkProfile = { token, nickname, suffix };
  notifyMemberChange();
}

function currentWatermark() {
  if (watermarkProfile && wx.getStorageSync(tokenKey) === watermarkProfile.token) return watermarkProfile;
  return {};
}

function onMemberChange(listener) {
  memberListeners.add(listener);
  return () => memberListeners.delete(listener);
}

function notifyMemberChange() {
  for (const listener of memberListeners) listener();
}

function hasSession() {
  return !!wx.getStorageSync(tokenKey);
}

function clearSession(token) {
  if (wx.getStorageSync(tokenKey) === token) {
    watermarkProfile = undefined;
    wx.removeStorageSync(tokenKey);
    notifyMemberChange();
  }
}

function pendingSession() {
  return startupPromise || renewal?.pending;
}

function isCurrentSession(token) {
  const current = wx.getStorageSync(tokenKey);
  return (
    !!current &&
    (current === token ||
      (renewal?.previous === token && renewal.replacement === current))
  );
}

async function renewSession(token) {
  if (wx.getStorageSync(tokenKey) === token) {
    clearSession(token);
    const attempt = { previous: token, replacement: "" };
    renewal = attempt;
    attempt.pending = login()
      .then((replacement) => {
        attempt.replacement = replacement || "";
      })
      .catch(() => {})
      .finally(() => {
        attempt.pending = undefined;
      });
  }

  const attempt = renewal;
  if (attempt?.previous !== token) return "";

  await attempt.pending;
  return isCurrentSession(token) ? attempt.replacement : "";
}

function startSession() {
  if (!startupPromise) {
    startupPromise = restoreSession()
      .catch(() => {})
      .finally(() => {
        startupPromise = undefined;
      });
  }

  return startupPromise;
}

async function restoreSession() {
  const token = wx.getStorageSync(tokenKey);
  if (token) {
    try {
      const member = await sendRequest("/me", { inviteHeaders: inviteEntry.headers("restore") }, token);
      // A cached token alone cannot tell whether WeChat will need to register again.
      if (member?.id && wx.getStorageSync(tokenKey) === token && wx.getStorageSync("firstInvite")) {
        wx.removeStorageSync("firstInvite");
      }
      setWatermarkProfile(member, token);
      if (member?.id && isCurrentSession(token) && wx.getStorageSync(memberKey) !== member.id) {
        wx.setStorageSync(memberKey, member.id);
        notifyMemberChange();
      }
      return;
    } catch (error) {
      if (error.status === 401) await renewSession(token);
      return;
    }
  }

  await login();
}

function openLogin() {
  wx.navigateTo({ url: "/subpackages/member/login/index" });
}

async function login() {
  if (hasSession()) {
    return;
  }

  if (!loginPromise) {
    loginPromise = new Promise((resolve, reject) => {
      wx.login({
        success: resolve,
        fail: () => reject(new Error("微信登录失败")),
      });
    })
      .then((login) => {
        if (inviteEntry.waitingForPage()) throw new Error("正在读取邀请参数");
        return sendRequest("/auth/wechat", {
          method: "POST",
          inviteHeaders: inviteEntry.headers("login"),
          data: { code: login.code, ...(wx.getStorageSync("firstInvite") ? { invite: wx.getStorageSync("firstInvite") } : {}) },
        });
      })
      .then(({ token, user_id }) => {
        if (!token) {
          throw new Error("微信登录失败，请重试");
        }

        if (hasSession()) return;

        wx.removeStorageSync("firstInvite");
        wx.setStorageSync(memberKey, user_id || "");
        wx.setStorageSync(tokenKey, token);
        notifyMemberChange();
        return token;
      })
      .finally(() => {
        loginPromise = undefined;
      });
  }

  return loginPromise;
}

async function logout() {
  const token = wx.getStorageSync(tokenKey);
  if (!token) {
    return;
  }

  try {
    await sendRequest("/auth/logout", { method: "POST" }, token);
  } catch (error) {
    if (error.status !== 401) {
      throw error;
    }
  }

  if (wx.getStorageSync(tokenKey) === token) wx.removeStorageSync("firstInvite");
  clearSession(token);
}

function canUseLocalDemo() {
  if (!config.allowLocalDemo) return false;

  try {
    return wx.getDeviceInfo?.()?.platform === "devtools";
  } catch {
    return false;
  }
}

async function localLogin() {
  if (!canUseLocalDemo()) {
    throw new Error("本地联调登录仅限开发者工具");
  }

  const device =
    wx.getStorageSync("btyx-local-device") || `devtools-${Date.now()}`;
  wx.setStorageSync("btyx-local-device", device);
  const result = await sendRequest("/auth/local", {
    method: "POST",
    data: { device },
  });
  wx.removeStorageSync("firstInvite");
  wx.setStorageSync(memberKey, result.user_id || "");
  wx.setStorageSync(tokenKey, result.token);
  notifyMemberChange();
}

module.exports = {
  tokenKey,
  onMemberChange,
  setWatermarkProfile,
  currentWatermark,
  hasSession,
  clearSession,
  pendingSession,
  isCurrentSession,
  renewSession,
  startSession,
  openLogin,
  login,
  logout,
  canUseLocalDemo,
  localLogin,
};
