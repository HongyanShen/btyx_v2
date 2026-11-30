const { materialTicket } = require("./files");

async function profilePhotoURL(fileID) {
  if (!fileID) return "";

  try {
    const ticket = await materialTicket(fileID);
    return ticket.previewPath || ticket.url || "";
  } catch {
    return "";
  }
}

module.exports = { profilePhotoURL };
