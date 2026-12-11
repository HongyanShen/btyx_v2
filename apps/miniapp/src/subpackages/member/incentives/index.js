const { loadIncentives } = require("../../../services/incentives");

const pageSize = 5;
const tierPreviewSize = 4;

Page({
  data: { loading: true, visibleRanks: [], hasMore: false, visibleTiers: [], totalTiers: 0, showAllTiers: false },
  onLoad(options) {
    this.modeKey = options.mode;
  },
  onShow() {
    return this.load();
  },
  onUnload() {
    this.unloaded = true;
  },
  async load() {
    if (this.refreshing) return;
    this.refreshing = true;
    this.setData({ loading: !this.data.mode, error: "" });
    try {
      const [mode] = await loadIncentives(this.modeKey);
      if (this.unloaded) return;
      if (!mode) {
        this.ranks = [];
        this.tiers = [];
        this.setData({ mode: null, visibleRanks: [], hasMore: false, visibleTiers: [], totalTiers: 0, showAllTiers: false });
        return;
      }

      const { ranks, tiers = [], ...summary } = mode;
      const showAllTiers = this.data.showAllTiers && tiers.length > tierPreviewSize;
      this.tiers = tiers;
      const priorCount = this.data.mode?.month === mode.month ? this.data.visibleRanks.length : 0;
      const visibleRanks = ranks.slice(0, Math.max(pageSize, priorCount));
      this.ranks = ranks;
      this.setData({
        mode: summary, visibleRanks, total: ranks.length,
        showAllTiers, totalTiers: tiers.length,
        visibleTiers: showAllTiers ? tiers : tiers.slice(0, tierPreviewSize),
        hasMore: visibleRanks.length < ranks.length,
      });
    } catch (e) {
      if (!this.unloaded) this.setData({ error: e.message });
    } finally {
      this.refreshing = false;
      if (!this.unloaded) this.setData({ loading: false });
    }
  },
  toggleTiers() {
    if (this.tiers.length <= tierPreviewSize) return;
    const showAllTiers = !this.data.showAllTiers;
    this.setData({
      showAllTiers,
      visibleTiers: showAllTiers ? this.tiers : this.tiers.slice(0, tierPreviewSize),
    });
  },
  onReachBottom() {
    this.loadMore();
  },
  loadMore() {
    if (!this.data.hasMore || this.appending || this.data.error) return;
    const offset = this.data.visibleRanks.length;
    const next = this.ranks.slice(offset, offset + pageSize);
    const patch = { hasMore: offset + next.length < this.ranks.length };
    next.forEach((row, i) => { patch["visibleRanks[" + (offset + i) + "]"] = row; });
    this.appending = true;
    this.setData(patch, () => { this.appending = false; });
  },
});
