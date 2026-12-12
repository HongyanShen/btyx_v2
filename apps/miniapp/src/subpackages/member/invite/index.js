const { request } = require("../../../services/request");
const { formatFen } = require("../../../services/money");
const { saveToAlbum } = require("../../../services/material-download");
const { FileMediaType } = require("../../../services/generated/enums");
const shareCover = "/subpackages/member/invite/share-cover.jpg";
const { shareCard } = require("../../../services/invite-entry");
const { sendRequest } = require("../../../services/http");
const { tokenKey } = require("../../../services/config");
const pageSize = 10;

function friendRewardHint(rules) {
  if (rules.enrollment_fen && rules.enrollment_fen !== "0") {
    return `好友首次报名审核通过后，你可获得 ${formatFen(rules.enrollment_fen)} 元报名奖励。`;
  }

  if (rules.first_order_fen && rules.first_order_fen !== "0") {
    return '好友首单基础报酬入账后，你可获得 ' + formatFen(rules.first_order_fen) + ' 元待结算奖励。';
  }

  if (rules.invite_fen && rules.invite_fen !== "0") {
    return "当前仅设注册奖励，入账记录可在「奖励明细」查看。";
  }
  return "邀请关系已建立，当前未设置邀请奖励。";
}

Page({
  data: { tab: "people", loading: true, pageSize, friends: [], receipts: [], friendCount: 0, receiptCount: 0 },
  onLoad() {
    wx.hideShareMenu?.();
  },
  onShow() {
    return this.load();
  },
  async load() {
    if (this.refreshing) return;
    const previousInviter = this.data.inviterId;
    this.refreshing = true;
    wx.hideShareMenu?.();
    this.setData({ loading: true, error: "", inviterId: "", posterPath: "" });
    try {
      const v = await request("/me/invitations");
      const r = v.rules;
      const friends = v.friends || [];
      const receipts = (v.receipts || []).map(x => ({ ...x, amount: formatFen(x.amount_fen) }));
      const sameInviter = previousInviter === v.code;
      this.records = { friends, receipts };
      this.setData({
        inviterId: v.code,
        friendRewardHint: friendRewardHint(r),
        friendCount: friends.length,
        receiptCount: receipts.length,
        friends: friends.slice(0, sameInviter ? Math.max(pageSize, this.data.friends.length) : pageSize),
        receipts: receipts.slice(0, sameInviter ? Math.max(pageSize, this.data.receipts.length) : pageSize),
        enrolled: v.enrolled,
        total: formatFen(v.total_fen),
        invite: formatFen(r.invite_fen),
        enroll: formatFen(r.enrollment_fen),
        firstOrder: formatFen(r.first_order_fen || "0"),
        pending: formatFen(v.pending_fen || "0"),
      });
      if (v.code) wx.showShareMenu({ menus: ["shareAppMessage"] });
    } catch (e) {
      this.setData({ error: e.message });
    } finally {
      this.refreshing = false;
      this.setData({ loading: false });
    }
  },
  setTab(e) {
    this.setData({ tab: e.currentTarget.dataset.tab });
  },
  onReachBottom() {
    this.loadMore();
  },
  loadMore() {
    if (!this.records || this.refreshing || this.appending || this.data.error) return;
    const key = this.data.tab === "people" ? "friends" : "receipts";
    const offset = this.data[key].length;
    const next = this.records[key].slice(offset, offset + pageSize);
    if (!next.length) return;
    const patch = {};
    next.forEach((row, index) => { patch[key + "[" + (offset + index) + "]"] = row; });
    this.appending = true;
    this.setData(patch, () => { this.appending = false; });
  },
  async requireIdentity() {
    const result = await wx.showModal({title:"分享前请先完成实名认证", confirmText:"去实名", cancelText:"稍后"});
    if (result.confirm) wx.navigateTo({url:"/subpackages/member/identity/index"});
  },
  onShareAppMessage() {
    if (!this.data.inviterId) return;

    const card = shareCard(this.data.inviterId);
    const session = wx.getStorageSync?.(tokenKey);
    if (session) sendRequest("/me", { inviteHeaders: card.inviteHeaders }, session).catch(() => {});
    return {
      title: "用简单创作，让内容变成收入",
      path: card.path,
      imageUrl: shareCover,
    };
  },
  async poster() {
    if (!this.data.inviterId) return this.requireIdentity();
    if (this.data.generating || this.data.posterPath) return;
    this.setData({ generating: true });
    try {
      const version = wx.getAccountInfoSync().miniProgram.envVersion;
      const { image } = await request(
        "/me/invite-code?version=" + encodeURIComponent(version),
      );
      const fs = wx.getFileSystemManager();
      const path =
        wx.env.USER_DATA_PATH + (image.startsWith("/9j/") ? "/invite-code.jpg" : "/invite-code.png");
      await new Promise((resolve, reject) =>
        fs.writeFile({
          filePath: path,
          data: image,
          encoding: "base64",
          success: resolve,
          fail: reject,
        }),
      );
      const ctx = wx.createCanvasContext("invitePoster", this);
      ctx.setFillStyle("#ffffff");
      ctx.fillRect(0, 0, 1000, 1280);
      ctx.drawImage(shareCover, 0, 0, 1000, 800);
      ctx.setFillStyle("#312744");
      ctx.setFontSize(54);
      ctx.fillText("微信扫一扫", 69, 1036);
      ctx.setFillStyle("#655775");
      ctx.setFontSize(32);
      ctx.fillText("也可长按识别小程序码", 69, 1103);
      ctx.drawImage(path, 548, 840, 400, 400);
      await new Promise((resolve) => ctx.draw(false, resolve));
      const poster = await new Promise((resolve, reject) =>
        wx.canvasToTempFilePath(
          {
            canvasId: "invitePoster",
            destWidth: 1000,
            destHeight: 1280,
            success: resolve,
            fail: reject,
          },
          this,
        ),
      );
      this.setData({ posterPath: poster.tempFilePath, posterReady: false });
    } catch (e) {
      wx.showToast({ title: e.message || "生成失败，请重试", icon: "none" });
    } finally {
      this.setData({ generating: false });
    }
  },
  posterLoaded() {
    this.setData({ posterReady: true });
  },
  posterLoadFailed() {
    this.closePoster();
    wx.showToast({ title: "预览失败，请重新生成", icon: "none" });
  },
  closePoster() {
    if (!this.data.savingPoster) this.setData({ posterPath: "", posterReady: false });
  },
  async savePoster() {
    const { posterPath, posterReady, savingPoster } = this.data;
    if (!posterPath || !posterReady || savingPoster) return;
    this.setData({ savingPoster: true });
    try {
      await saveToAlbum(posterPath, FileMediaType.FilePNG);
      this.setData({ posterPath: "", posterReady: false });
      wx.showToast({ title: "邀请海报已保存", icon: "success" });
    } catch {
      wx.showModal({
        title: "海报尚未保存",
        content: "请检查微信相册权限后重试。",
        confirmText: "去设置",
        cancelText: "返回预览",
        success: ({ confirm }) => {
          if (confirm) wx.openSetting({});
        },
      });
    } finally {
      this.setData({ savingPoster: false });
    }
  },
});
