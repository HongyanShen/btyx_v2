const { request, post, tokenKey } = require("../../../services/request");
const {
  isCurrentSession,
  pendingSession,
} = require("../../../services/session");
const { beijingDateTime } = require("../../../services/task-progress");

const deliveryLabels = {
  pending: "等待发送",
  sending: "正在发送",
  sent: "微信已受理",
  skipped: "已跳过",
  failed: "发送失败",
  unknown: "结果待核实",
};
const categories = {
  报名审核结果: "审核",
  发布审核结果: "审核",
  创作链接审核结果: "审核",
  作品已驳回: "审核",
  "作品已通过，可发布并提交链接": "审核",
  任务内容已更新: "任务",
  营销任务已分配: "任务",
  任务指派已撤回: "任务",
  任务重新派发: "任务",
  发布链接提交提醒: "任务",
  播放数据提交提醒: "任务",
  分发结算已入账: "结算",
  结算入账未通过: "结算",
  提现结果: "结算",
  点赞奖励已核定: "结算",
};

function visibleMessages(items, tab) {
  return tab === "全部"
    ? items
    : items.filter((item) => categories[item.title] === tab);
}

Page({
  data: {
    tabs: ["全部", "审核", "任务", "结算"],
    tab: "全部",
    loading: true,
    error: "",
    items: [],
    visible: [],
    detail: null,
  },

  onShow() {
    return this.load();
  },

  selectTab(event) {
    const tab = event.currentTarget.dataset.tab;
    this.setData({ tab, visible: visibleMessages(this.data.items, tab) });
  },

  async load() {
    const sequence = (this.sequence || 0) + 1;
    this.sequence = sequence;
    await pendingSession();
    if (sequence !== this.sequence) return;
    const token = wx.getStorageSync(tokenKey);
    if (!this.owner || !token || !isCurrentSession(this.owner))
      this.setData({ items: [], visible: [], detail: null });
    this.owner = token;
    this.setData({ loading: true, error: "" });
    try {
      const records = await request("/notifications");
      if (sequence !== this.sequence || !isCurrentSession(token)) return;
      const items = records.map((item) => ({
        ...item,
        delivery: deliveryLabels[item.delivery_state]
          ? "微信提醒 · " + deliveryLabels[item.delivery_state]
          : "",
        time: beijingDateTime(item.created_at).slice(5),
      }));
      this.setData({ items, visible: visibleMessages(items, this.data.tab) });
    } catch (error) {
      if (sequence === this.sequence) this.setData({ error: error.message });
    } finally {
      if (sequence === this.sequence) this.setData({ loading: false });
    }
  },

  closeDetail() {
    this.setData({ detail: null });
  },

  viewTask() {
    const path = this.data.detail?.task_path;
    if (!path || !isCurrentSession(this.owner)) return;
    wx.navigateTo({
      url: path,
      fail: () =>
        wx.showToast({ title: "任务详情打开失败，请重试", icon: "none" }),
    });
  },

  async read(event) {
    const id = event.currentTarget.dataset.id;
    const item = this.data.items.find((item) => item.id === id);
    if (!item || !isCurrentSession(this.owner)) return;
    this.setData({ detail: item });
    if (item.read) return;
    const owner = this.owner;
    try {
      await post("/notifications/" + encodeURIComponent(id) + "/read", {});
      if (!isCurrentSession(owner)) return;
      const items = this.data.items.map((record) =>
        record.id === id ? { ...record, read: true } : record,
      );
      this.setData({ items, visible: visibleMessages(items, this.data.tab) });
      require("../../../services/notification-badge").refreshBadge();
    } catch (error) {
      this.setData({ error: error.message });
    }
  },
});
