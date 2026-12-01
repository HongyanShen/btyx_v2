const { memberKey } = require("../../services/config");
const { hasSession, onMemberChange } = require("../../services/session");

Component({
  data: { tiles: Array.from({ length: 48 }, (_, index) => index), suffix: "" },
  lifetimes: {
    attached() {
      this.unsubscribe = onMemberChange(() => this.refresh());
      this.refresh();
    },
    detached() {
      this.unsubscribe();
    },
  },
  pageLifetimes: {
    show() {
      this.refresh();
    },
  },
  methods: {
    refresh() {
      const member = hasSession() && wx.getStorageSync(memberKey);
      const suffix = typeof member === "string" ? member.slice(-8) : "";
      if (suffix !== this.data.suffix) this.setData({ suffix });
    },
  },
});
