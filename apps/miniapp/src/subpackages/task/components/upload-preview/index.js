const { materialTicket, saveMaterial } = require("../../../../services/files");
const { FileMediaType, VideoPreviewState } = require("../../../../services/generated/enums");

const converting = {
  [VideoPreviewState.PreviewRunning]: { hint: "视频转码中…", delay: 3000 },
  [VideoPreviewState.PreviewDelayed]: { hint: "视频预览准备中…", delay: 30000 },
};

function expired(item) {
  return !!item.expiresAt && Date.parse(item.expiresAt) <= Date.now();
}

Component({
  properties: {
    fileIds: Array,
    fileId: String,
    localMedia: Object,
    video: Boolean,
    downloadable: Boolean,
    obscured: Boolean,
  },
  data: { items: [], savingFile: "", savingText: "", savedFiles: {} },
  observers: {
    "fileIds, fileId, localMedia, video, downloadable"() {
      if (this.mounted) this.refresh();
    },
  },
  lifetimes: {
    attached() {
      this.mounted = true;
      this.refresh();
    },
    detached() {
      this.mounted = false;
      this.revision++;
      clearTimeout(this.pollTimer);
    },
  },
  pageLifetimes: {
    show() {
      this.hidden = false;
      if (this.data.items.some((item) => item.delay || expired(item))) this.refresh();
    },
    hide() {
      this.hidden = true;
      clearTimeout(this.pollTimer);
    },
  },
  methods: {
    async refresh(retryId) {
      clearTimeout(this.pollTimer);
      const revision = this.revision = (this.revision || 0) + 1;
      const { fileId, fileIds, localMedia, video, downloadable } = this.data;
      const ids = fileId ? [fileId] : fileIds || [];
      const previous = new Map(this.data.items.map((item) => [item.id, item]));
      const items = ids.map((id) => {
        const local = localMedia?.[id];
        if (local?.src && this.failedLocal?.[id] !== local.src) return { id, ...local, video };
        const item = previous.get(id);
        if (id !== retryId && item?.src && !expired(item)) return item;
        return { id, src: "", loading: true };
      });
      this.setData({ items });
      await Promise.all(items.map(async (item) => {
        if (!item.loading) return;
        let source;
        try {
          const ticket = await materialTicket(item.id, { videoPreview: video || downloadable });
          source = {
            video: ticket.media_type === FileMediaType.FileMP4,
            src: ticket.previewPath || ticket.url || "", expiresAt: ticket.expires_at || "",
            poster: ticket.poster_url || "", ...converting[ticket.preview_state],
          };
          if (ticket.preview_state === VideoPreviewState.PreviewFailed) {
            const original = await materialTicket(item.id);
            source = { video: true, src: original.url || "", expiresAt: original.expires_at || "", hint: "转码失败，重试预览" };
          }
        } catch {
          source = { src: "" };
        }
        if (revision === this.revision) this.updateItem(item.id, { ...source, loading: false });
      }));
      const delays = this.data.items.map((item) => item.delay).filter(Boolean);
      if (revision === this.revision && !this.hidden && delays.length) {
        this.pollTimer = setTimeout(() => this.refresh(), Math.min(...delays));
      }
    },
    updateItem(id, fields) {
      this.setData({ items: this.data.items.map((item) => item.id === id ? { ...item, ...fields } : item) });
    },
    mediaError(event) {
      const { id, src } = event.currentTarget.dataset;
      if (!src || this.data.items.find((item) => item.id === id)?.src !== src) return;
      if (src === this.data.localMedia?.[id]?.src) {
        this.failedLocal = { ...this.failedLocal, [id]: src };
        if (this.data.video) return this.refresh(id);
      }
      this.updateItem(id, { src: "", loading: false });
    },
    retry(event) {
      return this.refresh(event.currentTarget.dataset.id);
    },
    async openVideo(event) {
      const { id } = event.currentTarget.dataset;
      if (this.data.items.some(expired)) await this.refresh();
      const index = this.data.items.findIndex((item) => item.id === id && item.src);
      if (index < 0) return;
      if (this.data.downloadable) {
        const item = this.data.items[index];
        wx.previewMedia({
          sources: [{ url: item.src, type: "video", poster: item.poster }],
          fail: ({ errMsg } = {}) => {
            if (!errMsg?.includes("cancel")) wx.showToast({ title: "视频预览失败，请重试", icon: "none" });
          },
        });
        return;
      }
      const player = wx.createVideoContext("clip-" + index, this);
      player.requestFullScreen();
      player.play();
    },
    async openImage(event) {
      const { id } = event.currentTarget.dataset;
      if (this.data.items.some(expired)) await this.refresh();
      const items = this.data.items.filter((item) => item.src && !item.video);
      const current = items.find((item) => item.id === id);
      if (!current) return;
      wx.previewImage({
        current: current.src, urls: items.map((item) => item.src),
        fail: ({ errMsg } = {}) => {
          if (!errMsg?.includes("cancel")) {
            this.mediaError({ currentTarget: { dataset: current } });
            wx.showToast({ title: "预览失败，请重试", icon: "none" });
          }
        },
      });
    },
    async save(event) {
      const id = event.currentTarget.dataset.id;
      if (this.data.savingFile) return;
      this.setData({ savingFile: id, savingText: "下载中…" });
      try {
        await saveMaterial(id, (attempt) => this.setData({ savingText: "重试 " + attempt + "/3" }));
        this.setData({ ["savedFiles." + id]: true });
        wx.showToast({ title: "已保存到相册", icon: "success" });
      } catch (error) {
        wx.showToast({ title: error.message, icon: "none" });
      } finally {
        this.setData({ savingFile: "", savingText: "" });
      }
    },
  },
});
