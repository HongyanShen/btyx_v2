const { apiBase } = require("./config");
const { request, tokenKey } = require("./request");
const { FileMediaType, FileStorage } = require("./generated/enums");

const blockSize = 4 * 1024 * 1024;
const retryLimit = 3;
const pause = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function downloadFile(id, ticket, range) {
  const local = ticket.storage === FileStorage.FileStorageLocal;
  const header = local
    ? { Authorization: "Bearer " + wx.getStorageSync(tokenKey) }
    : {};
  if (range) header.Range = range;
  return new Promise((resolve, reject) => {
    let contentRange = "";
    const task = wx.downloadFile({
      url: local ? apiBase + "/files/" + encodeURIComponent(id) : ticket.url,
      ...(Object.keys(header).length ? { header } : {}),
      timeout: 180000,
      success(result) {
        if (
          (result.statusCode === 200 || (range && result.statusCode === 206)) &&
          result.tempFilePath
        ) {
          resolve({
            path: result.tempFilePath,
            partial: result.statusCode === 206,
            contentRange,
          });
        } else {
          discard(result.tempFilePath);
          reject(new Error("素材下载失败"));
        }
      },
      fail: () => reject(new Error("素材下载失败")),
    });
    task?.onHeadersReceived?.(({ header: fields }) => {
      const key = Object.keys(fields || {}).find(
        (k) => k.toLowerCase() === "content-range",
      );
      contentRange = key ? fields[key] : "";
    });
  });
}

function fileOperation(fs, method, options) {
  return new Promise((resolve, reject) =>
    fs[method]({ ...options, success: resolve, fail: reject }),
  );
}

async function discard(path) {
  if (!path) return;
  const fs = wx.getFileSystemManager?.();
  if (fs?.unlink)
    await fileOperation(fs, "unlink", { filePath: path }).catch(() => {});
}

async function localBlockIO(state, fs, method, options) {
  try {
    return await fileOperation(fs, method, options);
  } catch (error) {
    // A quota or I/O error may leave a partial write. Restart with a native temporary file.
    state.wholeFile = true;
    throw error;
  }
}

function saveToAlbum(path, mediaType) {
  return new Promise((resolve, reject) => {
    const options = {
      filePath: path,
      success: resolve,
      fail: () => reject(new Error("保存失败，请检查相册权限与文件类型")),
    };
    if (mediaType === FileMediaType.FileMP4) wx.saveVideoToPhotosAlbum(options);
    else wx.saveImageToPhotosAlbum(options);
  });
}

async function downloadBlocks(id, ticket, state) {
  const fs = wx.getFileSystemManager();
  while (state.offset < ticket.size) {
    const end = Math.min(ticket.size, state.offset + blockSize) - 1;
    const block = await downloadFile(
      id,
      ticket,
      "bytes=" + state.offset + "-" + end,
    );
    // Some origins ignore Range and return the complete original file.
    if (!block.partial) return block.path;
    try {
      if (
        block.contentRange !==
        "bytes " + state.offset + "-" + end + "/" + ticket.size
      ) {
        state.wholeFile = true;
        throw new Error("无法确认下载分段");
      }
      const { data } = await localBlockIO(state, fs, "readFile", {
        filePath: block.path,
      });
      if (data.byteLength !== end - state.offset + 1)
        throw new Error("下载分段不完整");
      await localBlockIO(state, fs, state.offset ? "appendFile" : "writeFile", {
        filePath: state.path,
        data,
      });
      state.offset = end + 1;
    } finally {
      await discard(block.path);
    }
  }
  return state.path;
}

async function saveMaterial(id, onRetry) {
  const state = { offset: 0, path: "", wholeFile: false };
  let ticket, path;
  try {
    for (let attempt = 0; attempt <= retryLimit; attempt++) {
      try {
        ticket = await request(
          "/files/" + encodeURIComponent(id) + "/download",
        );
      } catch (error) {
        if ([400, 401, 403, 404].includes(error.status)) throw error;
        ticket = null;
      }
      if (ticket) {
        try {
          if (
            !state.wholeFile &&
            ticket.size > blockSize &&
            wx.env?.USER_DATA_PATH &&
            wx.getFileSystemManager
          ) {
            if (!state.path) {
              const ext =
                {
                  "video/mp4": "mp4",
                  "image/png": "png",
                  "image/gif": "gif",
                  "image/jpeg": "jpg",
                  "image/webp": "webp",
                }[ticket.media_type] || "bin";
              state.path =
                wx.env.USER_DATA_PATH +
                "/btyx-material-" +
                Date.now() +
                "-" +
                Math.random().toString(36).slice(2) +
                "." +
                ext;
            }
            path = await downloadBlocks(id, ticket, state);
          } else {
            path = (await downloadFile(id, ticket)).path;
          }
          break;
        } catch {
          if (state.wholeFile && state.path) {
            await discard(state.path);
            state.path = "";
          }
        }
      }
      if (attempt === retryLimit) throw new Error("素材下载失败，已重试 3 次");
      onRetry?.(attempt + 1);
      await pause(300 * 2 ** attempt);
    }
    await saveToAlbum(path, ticket.media_type);
  } finally {
    await discard(state.path);
    if (path !== state.path) await discard(path);
  }
}

module.exports = { downloadFile, saveMaterial, saveToAlbum };
