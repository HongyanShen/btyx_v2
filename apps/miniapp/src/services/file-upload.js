const { post, newKey } = require("./request");
const { fileInfo } = require("./file-info");

const uploadKeys = new Map();
const inFlight = new Map();
const progressByFile = new Map();
const listeners = new Set();

function onUploadProgress(listener) {
  listeners.add(listener);
  publishProgress();
  return () => listeners.delete(listener);
}

function publishProgress() {
  const values = [...progressByFile.values()];
  const progress = values.length ? Math.floor(values.reduce((sum, value) => sum + value, 0) / values.length) : -1;
  for (const listener of listeners) listener(progress);
}

function setProgress(path, value) {
  progressByFile.set(path, value);
  publishProgress();
}

function uploadToTOS(ticket, filePath) {
  return new Promise((resolve, reject) => {
    const task = wx.uploadFile({
      url: ticket.url,
      filePath,
      name: "file",
      formData: ticket.fields,
      timeout: 600000,
      // Only the signed form travels to TOS. Never forward our API Bearer token.
      success(response) {
        if (response.statusCode >= 200 && response.statusCode < 300) {
          resolve();

          return;
        }

        reject(new Error("对象存储拒绝上传（HTTP " + response.statusCode + "）"));
      },
      fail(error) {
        reject(new Error(/timeout/i.test(error?.errMsg || "") ? "上传超时" : "上传时网络连接中断"));
      },
    });
    task?.onProgressUpdate?.(({ progress }) => setProgress(filePath, progress));
  });
}

async function transfer(filePath) {
  const input = await fileInfo(filePath);
  let state = uploadKeys.get(filePath);
  if (!state || state.expiresAt <= Date.now()) {
    state = { key: newKey(), expiresAt: Date.now() + 600000 };
    uploadKeys.set(filePath, state);
  }

  const ticket = await post("/files/uploads", input, state.key);
  if (ticket.completed) {
    uploadKeys.delete(filePath);

    return ticket.id;
  }

  state.expiresAt = ticket.expires_at ? Date.parse(ticket.expires_at) : 0;
  let uploadError;

  try {
    await uploadToTOS(ticket, filePath);
  } catch (error) {
    uploadError = error;
  }

  try {
    const confirmed = await post(`/files/${ticket.id}/complete`, {});
    uploadKeys.delete(filePath);

    return confirmed.id;
  } catch (error) {
    throw new Error("上传失败：" + [uploadError?.message, error.message].filter(Boolean).join("，"));
  }
}

function upload(filePath) {
  if (inFlight.has(filePath)) {
    return inFlight.get(filePath);
  }

  setProgress(filePath, 0);
  const pending = transfer(filePath).finally(() => {
    inFlight.delete(filePath);
    progressByFile.delete(filePath);
    publishProgress();
  });
  inFlight.set(filePath, pending);

  return pending;
}

module.exports = { upload, onUploadProgress };
