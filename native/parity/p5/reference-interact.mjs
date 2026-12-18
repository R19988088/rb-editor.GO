// P5 参照版（WebView2 + 上游 React）音符交互对拍脚本：只做交互并打印 DOM 证据，
// 截图由 parity/tools/capture-client.ps1 通过 PrintWindow 抓取（WebView2 最小化时 CDP 截图会挂起）。
// 前置：参照版以 CDP 端口 9333 启动，窗口可见。
// 用法：node parity/p5/reference-interact.mjs [--port 9333]
import { connect, sleep } from "../tools/cdp.mjs";

const arg = (name, def) => {
  const i = process.argv.indexOf("--" + name);
  return i >= 0 ? process.argv[i + 1] : def;
};
const port = Number(arg("port", "9333"));
const c = await connect(port);
const ev = (js) => c.evaluate(js);

const backup = await ev(`(() => {
  const o = {};
  for (let i = 0; i < localStorage.length; i++) {
    const k = localStorage.key(i);
    if (k && k.startsWith("rb-editor.")) o[k] = localStorage.getItem(k);
  }
  for (const k of Object.keys(o)) localStorage.removeItem(k);
  return JSON.stringify(o);
})()`);

async function ready() {
  for (let k = 0; k < 120; k++) {
    await sleep(100);
    if (await ev(`document.readyState === "complete" && !!document.querySelector(".field") && document.fonts.status === "loaded"`)) return;
  }
  throw new Error("参照版页面加载超时");
}

const mouse = (type, x, y, extra = {}) =>
  c.send("Input.dispatchMouseEvent", {
    type,
    x,
    y,
    button: type === "mouseMoved" ? "none" : "left",
    buttons: type === "mousePressed" ? 1 : extra.dragging ? 1 : 0,
    clickCount: type === "mouseMoved" ? 0 : 1,
    ...extra,
  });

async function click(x, y) {
  await mouse("mouseMoved", x, y);
  await sleep(40);
  await mouse("mousePressed", x, y);
  await sleep(50);
  await mouse("mouseReleased", x, y);
  await sleep(180);
}

async function drag(x1, y1, x2, y2, steps = 6) {
  await mouse("mouseMoved", x1, y1);
  await sleep(40);
  await mouse("mousePressed", x1, y1);
  await sleep(60);
  for (let i = 1; i <= steps; i++) {
    const t = i / steps;
    await mouse("mouseMoved", x1 + (x2 - x1) * t, y1 + (y2 - y1) * t, { dragging: true });
    await sleep(55);
  }
  await mouse("mouseReleased", x2, y2);
  await sleep(200);
}

const snapshot = () =>
  ev(`JSON.stringify({
    vw: innerWidth, vh: innerHeight,
    field: (() => { const r = document.querySelector(".field").getBoundingClientRect(); return [+r.left.toFixed(3), +r.top.toFixed(3), +r.width.toFixed(3), +r.height.toFixed(3)]; })(),
    tool: [...document.querySelectorAll(".seg__btn")].find(e => e.classList.contains("is-on"))?.textContent.trim() || null,
    notes: [...document.querySelectorAll("[data-id]")].map(e => {
      const r = e.getBoundingClientRect(); const cs = getComputedStyle(e);
      return { id: e.getAttribute("data-id"), cls: e.className,
        rect: [+r.left.toFixed(2), +r.top.toFixed(2), +r.width.toFixed(2), +r.height.toFixed(2)],
        style: e.getAttribute("style") };
    })
  })`);

try {
  const origin = await ev(`location.origin`);
  await c.send("Page.navigate", { url: origin + "/?__p=p5ref" });
  await ready();
  await sleep(350);
  const s0 = JSON.parse(await snapshot());
  console.log("READY", JSON.stringify(s0));
  const [fl, ft, fw, fh] = s0.field;
  const hState = Math.round(fh);
  const judgeY = ft + hState - 62;
  const pxPerMs = 76 / (60000 / 175);
  const laneX = (side, lane) => fl + (side === 0 ? 66 + 144 + 24 + 48 * lane : 66 + 52 + 432 + 84 + 48 * lane);
  const timeY = (t) => judgeY - t * pxPerMs;

  // 1) 音符工具：单击 1P 主轨 0，800ms
  await click(laneX(0, 0), timeY(800));
  // 2) 长按：1P 主轨 1 从 1000ms 拖到 1400ms
  await drag(laneX(0, 1), timeY(1000), laneX(0, 1), timeY(1400));
  await sleep(200);
  console.log("AFTER_NOTE_LONG", await snapshot());

  // 3) 切到选择工具（真实 DOM click），再点选普通音符（用其 DOM 中心坐标）
  await ev(`(() => { [...document.querySelectorAll(".seg__btn")].find(e => e.textContent.trim() === "选择").click(); return true; })()`);
  await sleep(200);
  const rect = JSON.parse(await ev(`JSON.stringify((() => { const e=[...document.querySelectorAll("[data-id]")].find(e => e.classList.contains("note")); const r=e.getBoundingClientRect(); return [r.left+r.width/2, r.top+r.height/2]; })())`));
  await click(rect[0], rect[1]);
  await sleep(200);
  console.log("AFTER_SELECT", await snapshot());
} finally {
  await ev(`(() => {
    const o = JSON.parse(${JSON.stringify(backup)});
    for (let i = localStorage.length - 1; i >= 0; i--) {
      const k = localStorage.key(i);
      if (k && k.startsWith("rb-editor.") && !(k in o)) localStorage.removeItem(k);
    }
    for (const k of Object.keys(o)) localStorage.setItem(k, o[k]);
    return true;
  })()`).catch(() => {});
  c.close();
  await sleep(50);
}