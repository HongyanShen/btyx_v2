const { request, post } = require("../../../services/request");
const { platformLabels } = require("../../../services/labels");

Page({
  data: {
    accounts: [],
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
        accounts: result.accounts.map((row) => ({
          ...row,
          platformName: platformLabels[row.platform],
        })),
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
    this.setData({ platformIndex: Number(event.detail.value) });
  },
  async bind() {
    if (this.data.busy || !this.data.value.trim()) return;
    this.setData({ busy: true, error: "" });
    try {
      await post("/me/accounts", {
        platform: ["dy", "xhs"][this.data.platformIndex],
        value: this.data.value,
      });
      this.setData({ value: "" });
      await this.load();
    } catch (err) {
      this.setData({ error: err.message });
    } finally {
      this.setData({ busy: false });
    }
  },
  remove(event) {
    const { id, name } = event.currentTarget.dataset;
    if (this.data.busy) return;
    wx.showModal({
      title: "解绑分发账号",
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
