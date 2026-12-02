const { request, post } = require("../../../services/request");

Page({
  data: {
    groups: [[], []],
    platforms: ["抖音", "小红书"],
    platformIndex: 0,
    value: "",
    busy: false,
    loading: true,
    error: "",
  },
  onShow() {
    return this.load();
  },
  async load() {
    this.setData({ loading: true, error: "" });
    try {
      const result = await request("/me/accounts");
      this.setData({
        limit: result.limit,
        remainingByPlatform: ["dy", "xhs"].map((platform) => result.accounts.filter((row) => row.platform === platform && row.status === "approved").reduce((sum, row) => sum + row.remaining, 0)),
        counts: ["dy", "xhs"].map((platform) => result.accounts.filter((row) => row.platform === platform && row.status === "approved").length),
        groups: ["dy", "xhs"].map((platform) => result.accounts.filter((row) => row.platform === platform)),
      });
    } catch (err) {
      this.setData({ error: err.message });
    } finally {
      this.setData({ loading: false });
    }
  },
  input(event) {
    this.setData({ value: event.detail.value, error: "" });
  },
  select(event) {
    this.setData({ platformIndex: Number(event.currentTarget.dataset.index), value: "", adding: false, error: "" });
  },
  showForm() {
    this.setData({ adding: true });
  },
  async bind() {
    if (this.data.busy || !this.data.value.trim()) return;
    this.setData({ busy: true, error: "" });
    try {
      await post("/me/accounts", {
        platform: ["dy", "xhs"][this.data.platformIndex],
        value: this.data.value,
      });
      this.setData({ value: "", adding: false });
      await this.load();
    } catch (err) {
      this.setData({ error: err.message });
    } finally {
      this.setData({ busy: false });
    }
  },
  remove(event) {
    const { id, name, reason } = event.currentTarget.dataset;
    if (this.data.busy) return;
    if (reason) return wx.showModal({title:"暂时不能删除",content:reason,showCancel:false});
    wx.showModal({
      title: "删除分发账号",
      content: "解绑后不能用此账号提交新链接：" + name,
      success: async ({ confirm }) => {
        if (!confirm || this.data.busy) return;
        this.setData({ busy: true, error: "" });
        try {
          await post("/me/accounts/" + encodeURIComponent(id) + "/remove", {});
          await this.load();
        } catch (err) {
          this.setData({ error: err.message });
        } finally {
          this.setData({ busy: false });
        }
      },
    });
  },
});
