const { request, post } = require("../../../services/request");
const { upload, materialTicket } = require("../../../services/files");

const { beijingDateTime } = require("../../../services/task-progress");

Page({
  data: { records: [], files: [], explanation: "", busy: false, error: "" },
  onLoad(query) {
    this.creative = Boolean(query.work);
    this.id = query.work || query.submission;
    this.link = query.link || "";
    this.revision = Number(query.revision) || 0;
    this.readOnly = query.view === "1";
    return this.load();
  },
  async load() {
    try {
      const rows = await request(
        this.creative ? "/creative/works/" + encodeURIComponent(this.id) + "/appeals" : "/me/traffic-appeals?submission=" + encodeURIComponent(this.id),
      );
      const relevant = rows.filter((row) => !this.creative || !this.link || row.submission_id === this.link);
      const current = relevant.find((row) => !this.creative || row.revision === this.revision);
      this.setData({
        error: "",
        records: relevant.map((row) => ({
          ...row,
          due: row.review_due_at ? beijingDateTime(row.review_due_at) : "",
          label: {
            pending: "待审核",
            approved: row.settlement_exception ? "平台原因，已恢复结算资格" : "申诉通过",
            rejected: "申诉未通过，不予结算",
          }[row.status],
        })),
        closed: this.readOnly || Boolean(current && !current.can_resubmit),
      });
    } catch (err) {
      this.setData({ error: err.message });
    }
  },
  edit(event) {
    this.setData({ explanation: event.detail.value });
  },
  async add() {
    if (this.data.busy || this.data.files.length >= 9) return;
    this.setData({ busy: true, error: "" });
    try {
      const selected = await wx.chooseMedia({
        count: 9 - this.data.files.length,
        mediaType: ["image"],
      });
      for (const file of selected.tempFiles) {
        const id = await upload(file.tempFilePath);
        this.setData({
          files: [
            ...this.data.files,
            { id, src: file.tempFilePath, type: file.fileType },
          ],
        });
      }
    } catch (err) {
      this.setData({ error: err.message || "未添加附件" });
    } finally {
      this.setData({ busy: false });
    }
  },
  async preview(event) {
    try {
      const ticket = await materialTicket(event.currentTarget.dataset.id, {
        videoPreview: true,
      });
      await wx.previewMedia({
        sources: [
          {
            url: ticket.previewPath || ticket.url,
            type: ticket.media_type === "video/mp4" ? "video" : "image",
          },
        ],
      });
    } catch (err) {
      this.setData({ error: err.message });
    }
  },
  async submit() {
    if (this.data.busy || this.data.closed) return;
    if (!this.data.files.length || !this.data.explanation.trim())
      return this.setData({ error: "请填写申诉理由，并上传能看清原因的平台违规或下架通知截图" });
    this.setData({ busy: true, error: "" });
    try {
      await post(this.creative ? "/creative/works/" + this.id + "/appeals" : "/submissions/" + this.id + "/appeal", {
        ...(this.creative ? { revision: this.revision, link_id: this.link } : {}),
        files: this.data.files.map((file) => file.id),
        explanation: this.data.explanation,
      });
      this.setData({ files: [], explanation: "", closed: true });
      await this.load();
    } catch (err) {
      this.setData({ error: err.message });
    } finally {
      this.setData({ busy: false });
    }
  },
});
