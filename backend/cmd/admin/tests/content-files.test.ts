import { getByRole, getByText, waitFor } from "@testing-library/dom";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { upload } from "../static/api/files.js";
import { uploadContentFile } from "../static/modules/content/content-files.js";
import { syncMarketingFilePicker } from "../static/modules/tasks/marketing-file-state.js";

vi.mock("../static/api/files.js", async (original) => ({
  ...(await original<typeof import("../static/api/files.js")>()),
  upload: vi.fn(),
}));

beforeEach(() => {
  vi.resetAllMocks();
});

afterEach(() => {
  document.body.replaceChildren();
});

function attachmentPicker(existing: string[]) {
  document.body.innerHTML = [
    '<form><input type="hidden" name="kind" value="images">',
    "<div data-file-widget data-marketing-files>",
    '<input type="file" data-file-picker><div data-file-list>',
    ...existing.map(
      (id) =>
        '<div data-file-item><input type="hidden" name="files" value="' +
        id +
        '"></div>',
    ),
    "</div><p data-file-status hidden></p></div>",
    '<button type="submit">保存</button></form>',
  ].join("");

  const widget = document.querySelector<HTMLElement>("[data-file-widget]")!;
  const picker = widget.querySelector<HTMLInputElement>("[data-file-picker]")!;
  const submit = getByRole<HTMLButtonElement>(document.body, "button", {
    name: "保存",
  });
  const selected = () =>
    [...widget.querySelectorAll<HTMLInputElement>("input[name=files]")].map(
      ({ value }) => value,
    );

  syncMarketingFilePicker(widget);
  return { widget, picker, submit, selected };
}

function images(...names: string[]) {
  return names.map((name) => new File(["test"], name, { type: "image/png" }));
}

it("批量上传保留原有图片及成功图片的顺序，单张失败不影响其他图片", async () => {
  const first = Promise.withResolvers<string>();
  vi.mocked(upload)
    .mockReturnValueOnce(first.promise)
    .mockRejectedValueOnce(new Error("第二张图片上传失败"))
    .mockResolvedValueOnce("last-photo");

  const { widget, picker, submit, selected } = attachmentPicker([
    "existing-photo",
  ]);
  expect(picker.multiple).toBe(true);
  const pending = uploadContentFile(
    picker,
    images("first.png", "failed.png", "last.png"),
  );
  expect(upload).toHaveBeenCalledTimes(3);
  expect(widget.querySelectorAll('[role="progressbar"]')).toHaveLength(3);
  const update = vi.mocked(upload).mock.calls[0][2];
  update?.(0.46);
  expect(
    getByRole(widget, "progressbar", { name: "first.png" }).getAttribute(
      "aria-valuenow",
    ),
  ).toBe("46");
  expect(widget.getAttribute("aria-busy")).toBe("true");
  expect(submit.disabled).toBe(true);
  expect(selected()).toEqual(["existing-photo"]);

  first.resolve("first-photo");
  await pending;
  expect(selected()).toEqual(["existing-photo", "first-photo", "last-photo"]);
  expect(widget.hasAttribute("aria-busy")).toBe(false);
  expect(picker.disabled).toBe(false);
  expect(submit.disabled).toBe(false);
  expect(getByText(widget, /已上传 2 张，1 张失败。/).hidden).toBe(false);
  expect(getByText(widget, "第二张图片上传失败").hidden).toBe(false);
  vi.mocked(upload).mockResolvedValueOnce("second-photo");
  getByRole(widget, "button", { name: "重试" }).click();
  await waitFor(() =>
    expect(selected()).toEqual([
      "existing-photo",
      "first-photo",
      "second-photo",
      "last-photo",
    ]),
  );
  expect(widget.querySelector("[data-upload-slot]")).toBeNull();
});

it("按已有图片数量校验剩余名额", async () => {
  const existing = Array.from({ length: 8 }, (_, index) => "photo-" + index);
  const { widget, picker, selected } = attachmentPicker(existing);
  vi.mocked(upload).mockResolvedValue("ninth-photo");

  await uploadContentFile(picker, images("ninth.png", "tenth.png"));
  expect(getByText(widget, /最多 9 张/).hidden).toBe(false);
  expect(upload).not.toHaveBeenCalled();
  expect(selected()).toEqual(existing);

  await uploadContentFile(picker, images("ninth.png"));
  expect(upload).toHaveBeenCalledTimes(1);
  expect(selected()).toEqual([...existing, "ninth-photo"]);
  expect(picker.disabled).toBe(true);
});

it("移除前一张附件后，更新预览序号并保留已加载的小图", () => {
  const { widget } = attachmentPicker(["first", "second"]);
  const [first, second] = widget.querySelectorAll("[data-file-item]");
  const preview = document.createElement("button");
  preview.dataset.gallerySingle = "second";
  preview.setAttribute("aria-label", "预览附件 2");
  const image = document.createElement("img");
  preview.append(image);
  second.append(preview);

  first.remove();
  syncMarketingFilePicker(widget);
  expect(getByRole(widget, "button", { name: "预览附件 1" })).toBe(preview);
  expect(preview.querySelector("img")).toBe(image);
});

it("取消上传会中止传输，迟到的确认结果不能加入表单", async () => {
  const pending = Promise.withResolvers<string>();
  vi.mocked(upload).mockReturnValueOnce(pending.promise);
  const { widget, picker, submit, selected } = attachmentPicker([]);
  widget.dataset.media = "video";
  const file = new File(["video"], "clip.mp4", { type: "video/mp4" });
  const sending = uploadContentFile(picker, [file]);
  getByRole(widget, "button", { name: /取消上传/ }).click();
  expect(vi.mocked(upload).mock.calls[0][3]?.aborted).toBe(true);
  expect(submit.disabled).toBe(false);
  pending.resolve("late-confirmation");
  await sending;
  expect(selected()).toEqual([]);
});
