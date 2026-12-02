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
  作品已驳回: "审核",
  "作品已通过，可发布并提交链接": "审核",
  营销任务已分配: "任务",
  任务指派已撤回: "任务",
  任务重新派发: "任务",
  发布链接提交提醒: "任务",
  播放数据提交提醒: "任务",
  分发结算已入账: "结算",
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
      this.setData({ items: [], visible: [] });
    this.owner = token;
    this.setData({ loading: true, error: "" });
    try {
      const records = await request("/notifications");
      if (sequence !== this.sequence || !isCurrentSession(token)) return;
      const items = records.map((item) => ({
        ...item,
        delivery: deliveryLabels[item.delivery_state]
          ? "微信提醒 · " +
            (item.delivery_reason || deliveryLabels[item.delivery_state])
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

  async read(event) {
    const id = event.currentTarget.dataset.id;
    if (!this.data.items.some((item) => item.id === id && !item.read)) return;
    try {
      await post("/notifications/" + encodeURIComponent(id) + "/read", {});
      await this.load();
    } catch (error) {
      this.setData({ error: error.message });
    }
  },
});
