function stopReading(page) {
  page.readObserver?.disconnect();
  page.readObserver = null;
  clearInterval(page.readTimer);
  page.readTimer = null;
}

function watchAgreementEnd(page, scrollArea) {
  stopReading(page);
  if (page.readHidden || page.data.readReady || !page.data.agreement) return;

  // Scroll offsets are rounded to pixels. One visible pixel of the 2px end marker is enough.
  const observer = wx.createIntersectionObserver(page, { thresholds: [0, 0.5] });
  page.readObserver = observer;
  if (scrollArea) observer.relativeTo(scrollArea);
  else observer.relativeToViewport();
  observer.observe(".agreement-end", ({ intersectionRatio }) => {
    if (page.readObserver !== observer) return;
    if (intersectionRatio < 0.5) {
      clearInterval(page.readTimer);
      page.readTimer = null;
      if (page.data.readSeconds) page.setData({ readSeconds: 0 });
      return;
    }
    if (page.readTimer != null) return;
    page.setData({ readSeconds: 3 });
    page.readTimer = setInterval(() => {
      if (page.readObserver !== observer) return;
      const seconds = page.data.readSeconds - 1;
      if (!seconds) stopReading(page);
      page.setData({ readSeconds: seconds, readReady: seconds === 0 });
    }, 1000);
  });
}

module.exports = { stopReading, watchAgreementEnd };
