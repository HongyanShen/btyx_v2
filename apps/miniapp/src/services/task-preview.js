function promptTaskEnrollment() {
  wx.showModal({
    title: "报名通过后解锁",
    content: "报名营销分发员并通过审核后，即可查看完整任务并领取。",
    confirmText: "查看报名",
    cancelText: "先看看",
    success({ confirm }) {
      if (confirm) wx.navigateTo({ url: "/subpackages/member/enrollment/index" });
    },
  });
}

function openTaskCard(event) {
  wx.navigateTo({ url: event.currentTarget.dataset.url });
}

module.exports = { openTaskCard, promptTaskEnrollment };
