const { request } = require("./request");
const { FileMediaType, FileStorage } = require("./generated/enums");
const { upload } = require("./file-upload");
const { downloadFile, saveMaterial } = require("./material-download");

function chooseImage() {
  return new Promise((resolve, reject) => {
    const cancel = () => reject(new Error("未选择图片"));
    const selected = (path) => (path ? resolve(path) : cancel());
    if (typeof wx.chooseMedia === "function") {
      wx.chooseMedia({
        count: 1,
        mediaType: ["image"],
        success: (result) => selected(result.tempFiles?.[0]?.tempFilePath),
        fail: cancel,
      });
      return;
    }

    wx.chooseImage({
      count: 1,
      success: (result) => selected(result.tempFilePaths?.[0]),
      fail: cancel,
    });
  });
}

async function materialTicket(id, { videoPreview = false } = {}) {
  const path = `/files/${encodeURIComponent(id)}/download`;
  const ticket = await request(videoPreview ? path + "?view=preview" : path);
  if (
    ticket.storage === FileStorage.FileStorageLocal &&
    (ticket.media_type?.startsWith("image/") || (videoPreview && ticket.media_type === FileMediaType.FileMP4))
  ) {
    const previewPath = await downloadFile(id, ticket).then(result => result.path).catch(() => "");
    return { ...ticket, previewPath };
  }

  return ticket;
}

module.exports = { chooseImage, materialTicket, upload, saveMaterial };
