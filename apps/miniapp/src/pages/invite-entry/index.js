const inviteEntry = require("../../services/invite-entry");
const { startSession, hasSession } = require("../../services/session");
const { flushPending } = require("../../services/subscriptions");
const { sendRequest } = require("../../services/http");

Page({
  data: { message: "正在打开邀请…", retry: false },
  onLoad(query) {
    this.justLoaded = true;
    this.query = query || {};
    return this.enter();
  },
  onShow() {
    if (this.justLoaded) {
      this.justLoaded = false;
      return;
    }
    if (inviteEntry.waitingForPage()) {
      this.query = wx.getEnterOptionsSync?.()?.query || {};
      return this.enter();
    }
  },
  async enter() {
    if (this.busy) return;
    if (!inviteEntry.pageEntry(this.query)) {
      sendRequest("/me", { inviteHeaders: inviteEntry.headers("missing") }).catch(() => {});
      this.setData({ message: "未收到邀请码，请让好友重新分享卡片。", retry: false });
      return;
    }
    this.busy = true;
    try {
      await startSession();
      if (!hasSession()) {
        this.setData({ message: "微信登录失败，请重试。", retry: true });
        return;
      }
      flushPending().catch(() => {});
      wx.switchTab({ url: "/pages/home/index" });
    } finally {
      this.busy = false;
    }
  },
});
