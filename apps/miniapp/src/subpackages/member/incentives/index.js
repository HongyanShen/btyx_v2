const { loadIncentives } = require("../../../services/incentives");
Page({
  data: { loading: true },
  onLoad(options) {
    this.mode = options.mode;
  },
  onShow() {
    return this.load();
  },
  async load() {
    this.setData({ loading: true, error: "" });
    try {
      const modes = await loadIncentives();
      this.setData({ mode: modes.find((v) => v.key === this.mode) || null });
    } catch (e) {
      this.setData({ error: e.message });
    } finally {
      this.setData({ loading: false });
    }
  },
});
