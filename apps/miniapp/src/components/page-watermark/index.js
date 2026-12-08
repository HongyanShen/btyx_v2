const { currentWatermark, onMemberChange } = require("../../services/session");

const { onUploadProgress } = require("../../services/file-upload");

Component({
  data: { uploadProgress: -1, tiles: Array.from({ length: 48 }, (_, index) => index), nickname: "", suffix: "" },
  lifetimes: {
    attached() {
      this.stopProgress = onUploadProgress((uploadProgress) => this.setData({ uploadProgress }));
      this.unsubscribe = onMemberChange(() => this.refresh());
      this.refresh();
    },
    detached() {
      this.stopProgress();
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
