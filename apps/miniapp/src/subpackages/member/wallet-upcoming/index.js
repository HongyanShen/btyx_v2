const pages = {
  orders: { title: "订单明细", icon: "/assets/me/order.png" },
  history: {
    title: "达人切片",
    icon: "/assets/me/record.png",
    description: "达人官方授权的直播切片，剪好挂达人货盘，成交拿分成",
  },
  rookie: {
    title: "新手起号",
    icon: "/assets/me/guide.png",
    description: "每天发平台备好的视频，冲 1000 粉",
  },
  "me-points": { title: "我的点数", icon: "/assets/me/points.png" },
  points: { title: "点数", icon: "/assets/me/points.png" },
};

Page({
  data: { page: pages.orders },

  onLoad({ type }) {
    const page = Object.prototype.hasOwnProperty.call(pages, type)
      ? pages[type]
      : pages.orders;
    this.setData({ page });
    wx.setNavigationBarTitle({ title: page.title });
  },
});
