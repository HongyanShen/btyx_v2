import { expect, it, vi } from "vitest";
import { openMarketingGallery } from "../static/modules/tasks/marketing-gallery.js";
import * as files from "../static/api/files.js";

it("blocks playback while transcoding and switches to the ready preview", async () => {
  vi.useFakeTimers();
  const source = {
    storage: "tos",
    media_type: "video/mp4",
    name: "测试.mp4",
    url: "/original.mp4",
    preview_state: "running",
  };
  const lookup = vi
    .spyOn(files, "attachmentSource")
    .mockResolvedValueOnce(source)
    .mockResolvedValue({
      ...source,
      preview_state: "ready",
      url: "/preview.mp4",
      poster_url: "/cover.jpg",
    });
  document.body.innerHTML =
    '<button data-gallery-single="file"></button><dialog><span data-gallery-name></span><div data-gallery-stage><p data-gallery-message></p><div data-gallery-media><img data-gallery-image><video data-gallery-video></video></div></div><div data-gallery-strip></div><footer><button data-gallery-fullscreen></button><button data-gallery-download></button></footer></dialog>';
  const dialog = document.querySelector("dialog")!;
  dialog.showModal = () => {
    dialog.open = true;
  };
  dialog.close = () => {
    dialog.open = false;
    dialog.dispatchEvent(new Event("close"));
  };
  const video = dialog.querySelector("video")!;
  vi.spyOn(video, "pause").mockImplementation(() => {});
  vi.spyOn(video, "load").mockImplementation(() => {});
  try {
    openMarketingGallery(dialog, document.querySelector("button"));
    await vi.advanceTimersByTimeAsync(0);
    expect(
      dialog.querySelector("[data-gallery-message]")?.textContent,
    ).toContain("转码中");
    expect(video.hidden).toBe(true);
    expect(video.hasAttribute("src")).toBe(false);
    await vi.advanceTimersByTimeAsync(3000);
    expect(video.getAttribute("src")).toBe("/preview.mp4");
    expect(video.getAttribute("poster")).toBe("/cover.jpg");
    expect(lookup).toHaveBeenCalledTimes(2);
  } finally {
    dialog.close();
    vi.useRealTimers();
    vi.restoreAllMocks();
    document.body.replaceChildren();
  }
});
