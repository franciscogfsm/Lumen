const maxEntries = 2000;
const recordButton = document.querySelector("#record");
const saveButton = document.querySelector("#save");
const status = document.querySelector("#status");
let entries = [];
let recording = false;
let reachedLimit = false;
let startedAt = 0;

function captureEntry(entry) {
  const request = entry.request;
  const response = entry.response;
  const timestamp = Date.parse(entry.startedDateTime);
  if (!request || !response || !Number.isInteger(response.status) || response.status < 0 ||
      !Number.isFinite(timestamp) || timestamp < startedAt) return null;

  let url;
  try {
    url = new URL(request.url);
  } catch {
    return null;
  }
  if (url.protocol !== "http:" && url.protocol !== "https:") return null;
  url.username = "";
  url.password = "";
  url.search = "";
  url.hash = "";

  const time = Number.isFinite(entry.time) ? Math.max(0, entry.time) : 0;
  return {
    _artexExchangeId: "browser-" + crypto.randomUUID(),
    startedDateTime: new Date(timestamp).toISOString(),
    time,
    request: {
      method: request.method,
      url: url.href,
      httpVersion: request.httpVersion || "",
      cookies: [],
      headers: [],
      queryString: [],
      headersSize: -1,
      bodySize: -1,
    },
    response: {
      status: response.status,
      statusText: response.statusText || "",
      httpVersion: response.httpVersion || "",
      cookies: [],
      headers: [],
      content: { size: 0, mimeType: "" },
      redirectURL: "",
      headersSize: -1,
      bodySize: -1,
    },
    cache: {},
    timings: { send: 0, wait: time, receive: 0 },
  };
}

function updateControls() {
  recordButton.textContent = recording
    ? "Stop recording"
    : entries.length ? "Start new recording" : "Start recording";
  saveButton.disabled = recording || entries.length === 0;
  const count = `${entries.length} ${entries.length === 1 ? "request" : "requests"}`;
  if (reachedLimit) {
    status.textContent = `Recording stopped at the limit of ${count}. Save the capture before starting another.`;
  } else if (recording) {
    status.textContent = `Recording · ${count}`;
  } else {
    status.textContent = entries.length ? `Stopped · ${count}` : "Ready";
  }
}

function onRequestFinished(entry) {
  const captured = captureEntry(entry);
  if (!captured) return;
  entries.push(captured);
  if (entries.length >= maxEntries) {
    reachedLimit = true;
    stopRecording();
  }
  updateControls();
}

function stopRecording() {
  chrome.devtools.network.onRequestFinished.removeListener(onRequestFinished);
  recording = false;
}

recordButton.addEventListener("click", () => {
  if (recording) {
    stopRecording();
  } else {
    if (entries.length && !window.confirm("Replace the current capture?")) return;
    entries = [];
    reachedLimit = false;
    startedAt = Date.now();
    chrome.devtools.network.onRequestFinished.addListener(onRequestFinished);
    recording = true;
  }
  updateControls();
});

saveButton.addEventListener("click", () => {
  const har = { log: { version: "1.2", creator: { name: "Lumen Traffic Capture", version: "0.1.0" }, entries } };
  const blobUrl = URL.createObjectURL(new Blob([JSON.stringify(har)], { type: "application/json" }));
  const link = document.createElement("a");
  link.href = blobUrl;
  link.download = "lumen-browser-capture.har";
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(blobUrl), 1000);
});
