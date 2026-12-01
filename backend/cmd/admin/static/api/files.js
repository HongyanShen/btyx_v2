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
async function transfer(file, creativeMaterial) {
  const maximumMB = creativeMaterial ? 500 : 25;
  if (
    !Number.isSafeInteger(file.size) ||
    file.size < 1 ||
    file.size > maximumMB * 1024 * 1024
  ) {
    throw new Error(`请选择${maximumMB}MB以内的非空文件`);
  }
  const input = {
    name: file.name,
    media_type: fileMediaType(file),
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
  const ticket = await post("/files/uploads", input, state.key);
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
  const controller = new AbortController();
  const timeout = window.setTimeout(
    () => controller.abort(),
    creativeMaterial ? 6e5 : 18e4,
  );
  let uploadError;
  try {
    const response = await fetch(ticket.url, {
      method: "POST",
      body: form,
      credentials: "omit",
      referrerPolicy: "no-referrer",
      signal: controller.signal,
    });
    if (!response.ok) {
      uploadError = new Error("文件直传失败，请检查网络后重试");
    }
  } catch {
    uploadError = new Error("文件直传结果待确认，请检查网络后重试");
  } finally {
    window.clearTimeout(timeout);
  }
  try {
    const confirmed = await post(`/files/${ticket.id}/complete`, {});
    uploadKeys.delete(file);
    return confirmed.id;
  } catch (error) {
    throw uploadError ?? error;
  }
}
export function upload(file, creativeMaterial = false) {
  const existing = inFlight.get(file);
  if (existing) {
    return existing;
  }
  const pending = transfer(file, creativeMaterial).finally(() =>
    inFlight.delete(file),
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
