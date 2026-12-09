const { request } = require("../../../services/request");
const { formatFen } = require("../../../services/money");
Page({
  data: { tab: "people", loading: true, friends: [], receipts: [] },
  onShow() {
    return this.load();
  },
  async load() {
    this.setData({ loading: true, error: "" });
    try {
      const v = await request("/me/invitations");
      const r = v.rules;
      const rate = r.percent
        ? (
            Math.floor(r.basis_points / 100) +
            "." +
            String(r.basis_points % 100).padStart(2, "0")
          ).replace(/\.00$/, "") + "%"
        : formatFen(r.fixed_fen) + " 元";
      this.setData({
        code: v.code,
        friends: v.friends || [],
        enrolled: v.enrolled,
        total: formatFen(v.total_fen),
        receipts: (v.receipts || []).map((x) => ({
          ...x,
          amount: formatFen(x.amount_fen),
        })),
        invite: formatFen(r.invite_fen),
        enroll: formatFen(r.enrollment_fen),
        videos: r.videos,
        rate,
        payer: r.invitee_pays ? "被邀请人" : "平台",
      });
    } catch (e) {
      this.setData({ error: e.message });
    } finally {
      this.setData({ loading: false });
    }
  },
  setTab(e) {
    this.setData({ tab: e.currentTarget.dataset.tab });
  },
  copy() {
    wx.setClipboardData({ data: this.data.code });
  },
  onShareAppMessage() {
    return {
      title: "和我一起加入白兔严选",
      path: "/pages/home/index?invite=" + this.data.code,
    };
  },
  async poster() {
    if (this.data.generating) return;
    this.setData({ generating: true });
    try {
      const version = wx.getAccountInfoSync().miniProgram.envVersion;
      const { image } = await request(
        "/me/invite-code?version=" + encodeURIComponent(version),
      );
      const fs = wx.getFileSystemManager();
      const path =
        wx.env.USER_DATA_PATH + "/invite-code-" + this.data.code + ".png";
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
      ctx.setFillStyle("#30264f");
      ctx.fillRect(0, 0, 320, 452);
      ctx.setFillStyle("#e4d9ff");
      ctx.setFontSize(16);
      ctx.fillText("白兔严选", 24, 46);
      ctx.setFillStyle("#ffffff");
      ctx.setFontSize(28);
      ctx.fillText("邀请你一起接任务", 24, 96);
      ctx.setFontSize(15);
      ctx.fillText("长按小程序码，查看今日任务", 24, 130);
      ctx.setFillStyle("#ffffff");
      ctx.fillRect(42, 158, 236, 236);
      ctx.drawImage(path, 50, 166, 220, 220);
      ctx.setFillStyle("#e4d9ff");
      ctx.setFontSize(14);
      ctx.fillText("微信扫一扫 · 加入白兔严选", 70, 428);
      await new Promise((resolve) => ctx.draw(false, resolve));
      const poster = await new Promise((resolve, reject) =>
        wx.canvasToTempFilePath(
          {
            canvasId: "invitePoster",
            destWidth: 640,
            destHeight: 904,
            success: resolve,
            fail: reject,
          },
          this,
        ),
      );
      wx.previewImage({ urls: [poster.tempFilePath] });
    } catch (e) {
      wx.showToast({ title: e.message || "生成失败，请重试", icon: "none" });
    } finally {
      this.setData({ generating: false });
    }
  },
});
