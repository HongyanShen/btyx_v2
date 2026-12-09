const { startSession } = require("./services/session");

App({
  onLaunch(options = {}) {
    const code = options.query?.invite || options.query?.scene || "";
    if (/^[0-9A-Za-z]{27}$/.test(code) && !wx.getStorageSync(require("./services/config").tokenKey)) {
      wx.setStorageSync("firstInvite", code);
    } else {
      wx.removeStorageSync("firstInvite");
    }
  },
  onShow() {
    return startSession().then(() => require("./services/subscriptions").flushPending()).catch(() => {});
  },
  globalData: {},
});
