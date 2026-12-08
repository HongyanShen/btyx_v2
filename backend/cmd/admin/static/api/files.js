import { get, getBlob, post } from "./client.js";

const uploadKeys = new WeakMap();
const inFlight = new WeakMap();
const extensions = {
  jpg: "image/jpeg",
  jpeg: "image/jpeg",
  png: "image/png",
  gif: "image/gif",
  webp: "image/webp",
  mp4: "video/mp4",
};
function fileMediaType(file) {
  const declared = Object.values(extensions).find((type) => type === file.type);
  if (declared) {
    return declared;
  }
  const inferred = extensions[file.name.split(".").at(-1)?.toLowerCase() ?? ""];
  if (!file.type && inferred) {
    return inferred;
  }
  throw new Error("仅支持 JPG、PNG、GIF、WEBP 图片及 MP4 视频");
}
async function transfer(file, creativeMaterial, onProgress, signal) {
  signal?.throwIfAborted();
  const type = fileMediaType(file);
  const maximumMB = creativeMaterial || type === "video/mp4" ? 500 : 25;
  if (
    !Number.isSafeInteger(file.size) ||
    file.size < 1 ||
    file.size > maximumMB * 1024 * 1024
  ) {
    throw new Error(`请选择${maximumMB}MB以内的非空文件`);
  }
  const input = {
    name: file.name,
    media_type: type,
    size: file.size,
    ...(creativeMaterial ? { creative_material: true } : {}),
  };
  let state = uploadKeys.get(file);
  if (!state || state.expiresAt <= Date.now()) {
    state = {
      key: crypto.randomUUID(),
      expiresAt: Date.now() + 6e5,
    };
    uploadKeys.set(file, state);
  }
  const ticket = await post("/files/uploads", input, state.key, signal);
  signal?.throwIfAborted();
  if (ticket.completed) {
    uploadKeys.delete(file);
    return ticket.id;
  }
  state.expiresAt = ticket.expires_at ? Date.parse(ticket.expires_at) : 0;
  const form = new FormData();
  const fieldNames = Object.keys(ticket.fields);
  for (const key of fieldNames) {
    form.append(key, ticket.fields[key]);
  }
  // TOS requires the file part last. This request must never use the business
  // Axios client, its Authorization interceptor, or browser cookies.
  form.append("file", file);
  let uploadError;
  try {
    if (
      !onProgress ||
      new URL(ticket.url, location.href).origin === location.origin
    ) {
      const response = await fetch(ticket.url, {
        method: "POST",
        body: form,
        credentials: "omit",
        referrerPolicy: "no-referrer",
        signal: signal
          ? AbortSignal.any([signal, AbortSignal.timeout(600000)])
          : AbortSignal.timeout(600000),
      });
      if (!response.ok) throw new Error("对象存储响应 " + response.status);
      onProgress?.(1);
    } else
      await new Promise((resolve, reject) => {
        const request = new XMLHttpRequest();
        request.open("POST", ticket.url);
        request.withCredentials = false;
        request.timeout = maximumMB === 500 ? 600000 : 180000;
        request.upload.onprogress = (event) => {
          if (event.lengthComputable) onProgress?.(event.loaded / event.total);
        };
        request.onload = () =>
          request.status >= 200 && request.status < 300
            ? resolve()
            : reject(
                new Error("对象存储拒绝上传（HTTP " + request.status + "）"),
              );
        request.onerror = () => reject(new Error("上传时网络连接中断"));
        request.ontimeout = () => reject(new Error("上传超时"));
        const abort = () => request.abort();
        request.onabort = () =>
          reject(new DOMException("已取消上传", "AbortError"));
        request.onloadend = () => signal?.removeEventListener("abort", abort);
        signal?.addEventListener("abort", abort, { once: true });
        request.send(form);
      });
  } catch (error) {
    signal?.throwIfAborted();
    uploadError = error;
  }
  try {
    signal?.throwIfAborted();
    const confirmed = await post(
      `/files/${ticket.id}/complete`,
      {},
      undefined,
      signal,
    );
    signal?.throwIfAborted();
    uploadKeys.delete(file);
    return confirmed.id;
  } catch (error) {
    throw new Error(
      "上传失败：" +
        [uploadError?.message, error.message].filter(Boolean).join("，"),
    );
  }
}
export function upload(file, creativeMaterial = false, onProgress, signal) {
  const existing = inFlight.get(file);
  if (existing) {
    return existing;
  }
  const pending = transfer(file, creativeMaterial, onProgress, signal).finally(
    () => inFlight.delete(file),
  );
  inFlight.set(file, pending);
  return pending;
}
const previewRequests = new Map();

function previewTicket(id) {
  if (previewRequests.has(id)) return previewRequests.get(id);
  const request = get(`/files/${id}/download?view=preview`).finally(() =>
    previewRequests.delete(id),
  );
  previewRequests.set(id, request);
  return request;
}

export async function attachmentSource(id, allowLocal = true, preview = false) {
  const ticket = await (preview
    ? previewTicket(id)
    : get(`/files/${id}/download`));
  if (ticket.storage !== "local") {
    return {
      ...ticket,
      release: undefined,
    };
  }
  if (!allowLocal) throw new Error("当前账号无权预览历史本地附件");
  const blob = await getBlob(`/files/${id}`);
  const url = URL.createObjectURL(blob);
  return {
    ...ticket,
    url,
    release: () => URL.revokeObjectURL(url),
  };
}
export async function download(id) {
  const { url, release } = await attachmentSource(id);
  if (release) window.setTimeout(release, 6e4);
  const link = document.createElement("a");
  link.href = url;
  link.target = "_blank";
  link.rel = "noopener noreferrer";
  link.referrerPolicy = "no-referrer";
  document.body.append(link);
  link.click();
  link.remove();
}

export function fileProgress(status, file) {
  const label = document.createElement("label");
  label.textContent = file.name + " ";
  const bar = document.createElement("progress");
  bar.max = 1;
  bar.value = 0;
  label.append(bar);
  status.append(label);
  return (value) => {
    bar.value = value;
  };
}
