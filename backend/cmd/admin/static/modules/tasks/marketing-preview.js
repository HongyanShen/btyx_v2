import { attachmentSource } from "../../api/files.js";

const messages = {
  running: "转码中",
  delayed: "预览尚未就绪",
  failed: "转码失败",
};

export function watchMarketingPreview(id, allowLocal, signal, render) {
  let timer;
  signal.addEventListener("abort", () => clearTimeout(timer), { once: true });
  async function poll() {
    if (signal.aborted) return;
    let delay = 3000;
    if (!document.hidden) {
      let source;
      try {
        source = await attachmentSource(id, allowLocal, true);
      } catch (error) {
        if (signal.aborted) return;
        render(null, error.message || "暂时无法查询预览状态");
        if (error.status >= 400 && error.status < 500 && error.status !== 429)
          return;
        delay = 10000;
      }
      if (source) {
        if (signal.aborted) {
          source.release?.();
          return;
        }
        const remoteVideo =
          source.media_type === "video/mp4" && source.storage === "tos";
        const ready =
          !remoteVideo ||
          (source.preview_state === "ready" && source.url && source.poster_url);
        if (ready) {
          render(source, "");
          return;
        }
        render(source, messages[source.preview_state] || "预览尚未就绪");
        if (source.preview_state !== "running") delay = 30000;
      }
    }
    if (!signal.aborted) timer = setTimeout(poll, delay);
  }
  void poll();
}
