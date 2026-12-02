const { post } = require("../../../services/request");

Page({
  data: { form: false, body: "", busy: false, error: "", sent: false },

  onLoad(options) {
    if (options.from === "guide") {
      this.setData({ form: true });
      wx.setNavigationBarTitle({ title: "我的反馈" });
    }
  },

  input(event) {
    this.setData({ body: event.detail.value, error: "", sent: false });
  },

  async submit() {
    if (this.data.busy) return;
    const body = this.data.body.trim();
    if (!body) {
      this.setData({ error: "请填写反馈内容" });
      return;
    }
    this.setData({ busy: true, error: "", sent: false });
    try {
      await post("/feedback", { body });
      this.setData({ body: "", sent: true });
    } catch (error) {
      this.setData({ error: error.message });
    } finally {
      this.setData({ busy: false });
    }
  },
});
