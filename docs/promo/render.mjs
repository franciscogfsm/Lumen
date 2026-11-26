// Renders promo.html frame by frame with headless Chrome (CDP) and pipes the frames to ffmpeg.
// usage: node --experimental-websocket render.mjs <out.mp4|stillsDir> [--stills t1,t2,...] [--fps 60]
// Also writes sfx.json next to the output, the cue sheet audio.py turns into the soundtrack.
import { spawn } from "node:child_process";
import { writeFileSync, mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, dirname, resolve } from "node:path";
import { pathToFileURL, fileURLToPath } from "node:url";

const args = process.argv.slice(2);
const out = resolve(args[0]);
const opt = (k) => { const i = args.indexOf(k); return i > 0 ? args[i + 1] : undefined; };
const stills = opt("--stills")?.split(",").map(Number);
const fps = Number(opt("--fps") ?? 60);

const chrome = "C:/Program Files/Google/Chrome/Application/chrome.exe";
const port = 9334;
const proc = spawn(chrome, ["--headless=new", `--remote-debugging-port=${port}`, "--hide-scrollbars", "--allow-file-access-from-files",
  "--force-color-profile=srgb", `--user-data-dir=${mkdtempSync(join(tmpdir(), "lumen-promo-"))}`, "about:blank"]);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let wsUrl;
for (let i = 0; i < 50 && !wsUrl; i++) {
  await sleep(300);
  try { wsUrl = (await (await fetch(`http://127.0.0.1:${port}/json`)).json()).find((t) => t.type === "page")?.webSocketDebuggerUrl; } catch {}
}
const ws = new WebSocket(wsUrl);
await new Promise((r) => (ws.onopen = r));
let seq = 0; const pending = new Map();
ws.onmessage = (e) => { const m = JSON.parse(e.data); if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); } };
const send = (method, params = {}) => new Promise((r) => { const id = ++seq; pending.set(id, r); ws.send(JSON.stringify({ id, method, params })); });
const ev = async (expression) => {
  const r = await send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
  if (r.result?.exceptionDetails) throw new Error(JSON.stringify(r.result.exceptionDetails));
  return r.result?.result?.value;
};

await send("Page.enable");
await send("Emulation.setDeviceMetricsOverride", { width: 1920, height: 1080, deviceScaleFactor: 1, mobile: false });
const page = pathToFileURL(join(dirname(fileURLToPath(import.meta.url)), "promo.html")).href;
await send("Page.navigate", { url: page });
await sleep(1500);
await ev("window.ready");
const broken = await ev("[...document.images].filter(i => !i.naturalWidth).map(i => i.src)");
if (broken.length) throw new Error("images failed: " + broken.join(", "));
const duration = await ev("window.DURATION");
writeFileSync(join(stills ? out : dirname(out), "sfx.json"), JSON.stringify({ duration, cues: await ev("window.SFX") }, null, 1));

const shot = async (t, fmt) => {
  await ev(`render(${t})`);
  const { result } = await send("Page.captureScreenshot", { format: fmt, quality: fmt === "jpeg" ? 95 : undefined, optimizeForSpeed: true });
  return Buffer.from(result.data, "base64");
};

if (stills) {
  for (const t of stills) writeFileSync(join(out, `t${t.toFixed(2)}.png`), await shot(t, "png"));
} else {
  const ff = spawn("ffmpeg", ["-y", "-loglevel", "error", "-f", "image2pipe", "-framerate", String(fps), "-c:v", "mjpeg", "-i", "-",
    "-c:v", "libx264", "-preset", "slow", "-crf", "16", "-pix_fmt", "yuv420p", "-movflags", "+faststart", out], { stdio: ["pipe", "inherit", "inherit"] });
  const n = Math.round(duration * fps);
  for (let i = 0; i < n; i++) {
    const buf = await shot(i / fps, "jpeg");
    if (!ff.stdin.write(buf)) await new Promise((r) => ff.stdin.once("drain", r));
    if (i % 120 === 0) console.log(`frame ${i}/${n}`);
  }
  ff.stdin.end();
  await new Promise((r) => ff.on("close", r));
}
ws.close(); proc.kill();
console.log("done", out);
