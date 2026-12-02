const assert = require("node:assert/strict");
const test = require("node:test");
const { saveMaterial } = require("../src/services/files");

function setup(t, download, size = 0) {
  const original = global.wx;
  t.after(() => {
    global.wx = original;
  });
  const calls = { tickets: 0, downloads: [], album: [] };
  global.wx = {
    getStorageSync: () => "session",
    request(opts) {
      calls.tickets++;
      opts.success({
        statusCode: 200,
        data: {
          code: 0,
          data: {
            size,
            storage: "tos",
            media_type: "video/mp4",
            url: "https://cdn.example/" + calls.tickets,
          },
        },
      });
    },
    downloadFile(opts) {
      calls.downloads.push(opts);
      return download(opts, calls.downloads.length);
    },
    saveVideoToPhotosAlbum(opts) {
      calls.album.push(opts.filePath);
      opts.success();
    },
  };
  return calls;
}

test("签名失效与下载断网后自动重试，成功只存一次相册", async (t) => {
  const calls = setup(t, (o, n) => {
    if (n === 1) o.success({ statusCode: 403 });
    else if (n < 4) o.fail({});
    else o.success({ statusCode: 200, tempFilePath: "video.mp4" });
  });
  await saveMaterial("file");
  assert.equal(calls.downloads.length, 4);
  assert.equal(calls.tickets, 4);
  assert.deepEqual(calls.album, ["video.mp4"]);
  assert.ok(calls.downloads.every((o) => !o.header?.Authorization));
});

test("首次及三次重试都失败后结束，相册拒绝不重复下载", async (t) => {
  const calls = setup(t, (o) => o.fail({}));
  await assert.rejects(saveMaterial("file"), /3 次/);
  assert.equal(calls.downloads.length, 4);
  assert.equal(calls.album.length, 0);
  wx.downloadFile = (o) => {
    calls.downloads.push(o);
    o.success({ statusCode: 200, tempFilePath: "video.mp4" });
  };
  wx.saveVideoToPhotosAlbum = (o) => o.fail({});
  await assert.rejects(saveMaterial("file"), /相册权限/);
  assert.equal(calls.downloads.length, 5);
});

const firstBlock = 4 * 1024 * 1024;
function memoryFS() {
  const files = new Map();
  wx.env = { USER_DATA_PATH: "/data" };
  wx.getFileSystemManager = () => ({
    readFile({ filePath, success }) {
      success({ data: files.get(filePath) });
    },
    writeFile({ filePath, data, success }) {
      files.set(filePath, Buffer.from(data));
      success({});
    },
    appendFile({ filePath, data, success }) {
      files.set(
        filePath,
        Buffer.concat([files.get(filePath), Buffer.from(data)]),
      );
      success({});
    },
    unlink({ filePath, success }) {
      files.delete(filePath);
      success({});
    },
  });
  return files;
}

test("视频中段失败后使用新签名续传，相册收到完整且不重复的字节", async (t) => {
  const size = firstBlock + 8;
  const ranges = [];
  const calls = setup(
    t,
    (opts, n) => {
      ranges.push(opts.header.Range);
      let onHeader;
      queueMicrotask(() => {
        if (n === 2) {
          opts.fail({});
          return;
        }
        const start = n === 1 ? 0 : firstBlock;
        const end = n === 1 ? firstBlock - 1 : size - 1;
        onHeader({
          header: {
            "Content-Range": "bytes " + start + "-" + end + "/" + size,
          },
        });
        files.set("tmp" + n, Buffer.alloc(end - start + 1, n));
        opts.success({ statusCode: 206, tempFilePath: "tmp" + n });
      });
      return {
        onHeadersReceived(fn) {
          onHeader = fn;
        },
      };
    },
    size,
  );
  const files = memoryFS();
  let saved;
  wx.saveVideoToPhotosAlbum = (opts) => {
    saved = files.get(opts.filePath);
    opts.success({});
  };
  const retries = [];
  await saveMaterial("video", (n) => retries.push(n));
  assert.deepEqual(retries, [1]);
  assert.equal(calls.tickets, 2);
  assert.deepEqual(ranges, [
    "bytes=0-4194303",
    "bytes=4194304-4194311",
    "bytes=4194304-4194311",
  ]);
  assert.equal(saved.length, size);
  assert.equal(saved[firstBlock - 1], 1);
  assert.deepEqual(saved.subarray(firstBlock), Buffer.alloc(8, 3));
  assert.equal(files.size, 0);
});

test("存储服务忽略 Range 返回整份素材时直接保存完整响应", async (t) => {
  const calls = setup(
    t,
    (o) => o.success({ statusCode: 200, tempFilePath: "whole.mp4" }),
    firstBlock + 8,
  );
  memoryFS();
  await saveMaterial("video");
  assert.equal(calls.tickets, 1);
  assert.deepEqual(calls.album, ["whole.mp4"]);
});
