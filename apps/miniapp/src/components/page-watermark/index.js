const { currentWatermark, onMemberChange } = require("../../services/session");

Component({
  data: { tiles: Array.from({ length: 48 }, (_, index) => index), nickname: "", suffix: "" },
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
      const { nickname = "", suffix = "" } = currentWatermark();
      if (nickname !== this.data.nickname || suffix !== this.data.suffix) this.setData({ nickname, suffix });
    },
  },
});
