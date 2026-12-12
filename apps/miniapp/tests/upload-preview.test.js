const assert = require("node:assert/strict");
const test = require("node:test");
const { readFileSync } = require("node:fs");
const { join } = require("node:path");

test("选择创作发布账号时保留素材封面并移除原生视频与播放图标", () => {
  const dir = join(__dirname, "../src/subpackages/task");
  const brief = readFileSync(join(dir, "creative/brief.wxml"), "utf8");
  const preview = readFileSync(join(dir, "components/upload-preview/index.wxml"), "utf8");
  assert.match(brief, /<upload-preview\b[^>]*obscured="{{choosing}}"/);
  assert.match(preview, /<image wx:if="{{item.poster}}"[^>]+\/>\s*<block wx:if="{{!obscured}}">\s*<video wx:if="{{!item.poster}}"[^>]+\/>\s*<cover-view class="material-play">[^<]+<\/cover-view>\s*<\/block>/);
});

test("上传缩略图保留选图顺序，重新进入后按文件 ID 恢复，失效图片可重试", async (t) => {
  const original = { wx: global.wx, Component: global.Component };
  t.after(() => Object.assign(global, original));
  let definition, opened;
  let signatures = 0;
  const attempts = [];
  global.Component = (value) => { definition = value; };
  global.wx = {
    getStorageSync: () => "session",
    request(options) {
      const id = options.url.match(/files\/([^/]+)\/download/)[1];
      attempts.push(id);
      const data = { storage: "tos", media_type: "image/jpeg", url: "https://example.test/" + id + ++signatures };
      options.success({ statusCode: 200, data: { code: 0, data } });
    },
    previewImage(options) { opened = options; },
  };
  require("../src/subpackages/task/components/upload-preview/index");
  const make = (localMedia) => ({
    ...definition.methods,
    data: { ...definition.data, fileIds: ["a", "b"], localMedia },
    setData(patch) { Object.assign(this.data, patch); },
  });
  const selected = make({ a: { src: "local-a" }, b: { src: "local-b" } });
  await selected.refresh();
  await selected.openImage({ currentTarget: { dataset: { id: "b" } } });
  assert.deepEqual(opened.urls, ["local-a", "local-b"]);
  assert.equal(opened.current, "local-b");
  assert.deepEqual(attempts, []);

  const restored = make({});
  await restored.refresh();
  assert.deepEqual(attempts, ["a", "b"]);
  const failed = restored.data.items[0];
  restored.mediaError({ currentTarget: { dataset: { id: failed.id, src: failed.src } } });
  assert.equal(restored.data.items[0].src, "");
  await restored.retry({ currentTarget: { dataset: { id: "a" } } });
  assert.notEqual(restored.data.items[0].src, failed.src);
  assert.deepEqual(attempts, ["a", "b", "a"]);

  const calls = [];
  global.wx.createVideoContext = (name, owner) => {
    assert.equal(owner, selected);
    assert.equal(name, "clip-0");
    return {
      requestFullScreen() { calls.push("fullscreen"); },
      play() { calls.push("play"); },
    };
  };
  selected.data = { ...selected.data, video: true, fileIds: ["video"], localMedia: { video: { src: "local.mp4", poster: "cover.jpg" } } };
  await selected.refresh();
  assert.equal(selected.data.items[0].poster, "cover.jpg");
  await selected.openVideo({ currentTarget: { dataset: { id: "video" } } });
  assert.deepEqual(calls, ["fullscreen", "play"]);

  const gallery = make({});
  gallery.data.downloadable = true;
  gallery.data.fileIds = ["photo1", "clip", "photo2"];
  global.wx.request = (options) => {
    const id = options.url.match(/files\/([^/]+)\/download\?view=preview$/)[1];
    const data = { storage: "tos", media_type: id === "clip" ? "video/mp4" : "image/png", url: "https://example.test/" + id };
    if (id === "clip") data.poster_url = "https://example.test/cover";
    options.success({ statusCode: 200, data: { code: 0, data } });
  };
  await gallery.refresh();
  assert.equal(gallery.data.items[1].video, true);
  assert.equal(gallery.data.items[1].poster, "https://example.test/cover");
  await gallery.openImage({ currentTarget: { dataset: { id: "photo2" } } });
  assert.equal(opened.current, "https://example.test/photo2");
  assert.deepEqual(opened.urls, ["https://example.test/photo1", "https://example.test/photo2"]);
  global.wx.previewMedia = (options) => { opened = options; };
  await gallery.openVideo({ currentTarget: { dataset: { id: "clip" } } });
  assert.equal(opened.sources[0].url, "https://example.test/clip");
  assert.equal(opened.sources[0].type, "video");
});

test("报名回填已有两面证件，点国徽面直接预览，换图后按新的文件 ID 回显", async (t) => {
  const previous = { wx: global.wx, Component: global.Component };
  t.after(() => Object.assign(global, previous));
  let definition, opened;
  global.Component = (value) => { definition = value; };
  require("../src/subpackages/member/components/identity-photos/index");
  global.wx = {
    getStorageSync: () => "session",
    request(options) {
      const id = options.url.match(/files\/([^/]+)\/download/)[1];
      options.success({ statusCode: 200, data: { code: 0, data: { url: "https://example.test/" + id } } });
    },
    previewImage(options) { opened = options; },
  };
  const component = {
    ...definition.methods, data: { ...definition.data, frontId: "one", backId: "two" },
    setData(fields) { Object.assign(this.data, fields); },
  };
  await Promise.all([component.restoreSide("front"), component.restoreSide("back")]);
  await component.previewPhoto({ currentTarget: { dataset: { side: "back" } } });
  assert.equal(opened.current, "https://example.test/two");
  assert.deepEqual(opened.urls, ["https://example.test/one", "https://example.test/two"]);
  component.data.backId = "new";
  await component.restoreSide("back");
  assert.equal(component.data.back, "https://example.test/new");
});

test("旧存储的视频经鉴权下载后播放，私有云视频直接使用短期地址", async (t) => {
  const previous = global.wx;
  t.after(() => { global.wx = previous; });
  const { materialTicket } = require("../src/services/files");
  const downloads = [];
  let storage = "local";
  global.wx = {
    getStorageSync: () => "test-session",
    request(options) {
      assert.match(options.url, /\/files\/clip\/download\?view=preview$/);
      const data = { storage, media_type: "video/mp4", url: storage === "tos" ? "https://example.test/clip" : "" };
      options.success({ statusCode: 200, data: { code: 0, data } });
    },
    downloadFile(options) {
      downloads.push(options);
      options.success({ statusCode: 200, tempFilePath: "wxfile://clip.mp4" });
    },
  };
  assert.equal((await materialTicket("clip", { videoPreview: true })).previewPath, "wxfile://clip.mp4");
  assert.equal(downloads[0].header.Authorization, "Bearer test-session");
  storage = "tos";
  assert.equal((await materialTicket("clip", { videoPreview: true })).url, "https://example.test/clip");
  assert.equal(downloads.length, 1);
});
