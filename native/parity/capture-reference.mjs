// 参照版黄金集采集：连接参照版（WebView2 版 RBEditor，CDP 端口 9333），
// 逐个状态重新加载页面 → 执行 setup → 截屏（*.png）+ 导出元素布局 JSON（*.layout.json）。
//
// 用法：node capture-reference.mjs [--port 9333] [--out ../golden]
//
// 注意：参照版的设置存在 localStorage（rb-editor.*）。采集前先清空让所有状态从默认值开始，
// 采集结束后恢复原始存储，避免污染用户设置。

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { connect, sleep } from "./tools/cdp.mjs";

const here = path.dirname(fileURLToPath(import.meta.url));
const arg = (name, def) => {
  const i = process.argv.indexOf("--" + name);
  return i >= 0 ? process.argv[i + 1] : def;
};
const port = Number(arg("port", "9333"));
const outDir = path.resolve(arg("out", path.join(here, "golden")));
fs.mkdirSync(outDir, { recursive: true });

// 注入到每个页面的点击助手（导航后被清空，每次导航后重新注入）
const HELPERS = `
window.__parity = {
  clickText(sel, text) {
    const el = [...document.querySelectorAll(sel)].find((e) => e.textContent.trim() === text);
    if (!el) throw new Error("clickText 找不到: " + sel + " / " + text);
    el.click();
    return true;
  },
  clickContains(sel, text) {
    const el = [...document.querySelectorAll(sel)].find((e) => e.textContent.includes(text));
    if (!el) throw new Error("clickContains 找不到: " + sel + " / " + text);
    el.click();
    return true;
  },
  clickCheck(label) {
    const t = [...document.querySelectorAll(".chk__text, .chk-row, .tb__row")].find(
      (e) => e.textContent.trim() === label,
    );
    if (!t) throw new Error("clickCheck 找不到: " + label);
    const row = t.closest(".tb__row, .chk-row") || t.closest(".chk").parentElement;
    row.click();
    return true;
  },
};
`;

// 遍历状态。每个状态都从全新加载的页面开始，互不影响。
// query：附加在根地址后的参数（?dialog=song 等）；setup：页面就绪后执行的 JS。
const STATES = [
  { id: "01-main-default" },
  { id: "02-menu-file", setup: `__parity.clickText(".menu__btn", "文件")` },
  { id: "03-menu-edit", setup: `__parity.clickText(".menu__btn", "编辑")` },
  { id: "04-dialog-song", query: "?dialog=song" },
  { id: "05-dialog-cover", query: "?dialog=cover" },
  { id: "06-dialog-export", query: "?dialog=export" },
  { id: "07-tool-select", setup: `__parity.clickText(".seg__btn", "选择")` },
  { id: "08-tool-slide", setup: `__parity.clickText(".seg__btn", "Slide")` },
  { id: "09-tool-bpm", setup: `__parity.clickText(".seg__btn", "BPM 变化")` },
  { id: "10-tool-reflect", setup: `__parity.clickText(".seg__btn", "反射目标")` },
  { id: "11-tool-chain", setup: `__parity.clickText(".seg__btn", "Chain")` },
  { id: "12-tool-speed", setup: `__parity.clickText(".seg__btn", "下落速度")` },
  { id: "13-quant-8", setup: `__parity.clickText(".quant__btn", "1/8")` },
  { id: "14-display-split-top", setup: `__parity.clickCheck("TOP 0123 TOP 456 TOP")` },
  { id: "15-display-nogrid", setup: `__parity.clickCheck("小节线 / 量化线")` },
  { id: "16-diff-medium", setup: `__parity.clickText(".diffs__tab", "Medium")` },
  { id: "17-rate-0.5x", setup: `document.querySelector(".transport__btn--small").click()` },
  { id: "18-panel-mute-blue", setup: `document.querySelector(".side--blue .side__mute").click()` },
];

// 导出当前页面上 #root 内所有可见元素的位置与关键样式，供原生版逐元素对齐。
const LAYOUT_JS = `(() => {
  const out = [];
  const all = document.querySelectorAll("#root, #root *");
  for (const el of all) {
    const r = el.getBoundingClientRect();
    if (r.width <= 0 || r.height <= 0) continue;
    if (r.right <= 0 || r.bottom <= 0 || r.left >= innerWidth || r.top >= innerHeight) continue;
    const cs = getComputedStyle(el);
    if (cs.visibility === "hidden" || cs.display === "none" || cs.opacity === "0") continue;
    const cls = typeof el.className === "string" ? el.className.trim() : "";
    const ownText = [...el.childNodes]
      .filter((n) => n.nodeType === 3)
      .map((n) => n.textContent.trim())
      .filter(Boolean)
      .join(" ")
      .slice(0, 60);
    const item = {
      tag: el.tagName.toLowerCase(),
      cls,
      rect: [
        Math.round(r.left * 100) / 100,
        Math.round(r.top * 100) / 100,
        Math.round(r.width * 100) / 100,
        Math.round(r.height * 100) / 100,
      ],
    };
    if (ownText) item.text = ownText;
    if (el.id) item.id = el.id;
    item.fs = cs.fontSize;
    item.fw = cs.fontWeight;
    item.color = cs.color;
    if (cs.backgroundColor !== "rgba(0, 0, 0, 0)") item.bg = cs.backgroundColor;
    if (cs.borderRadius !== "0px") item.br = cs.borderRadius;
    if (cs.borderTopWidth !== "0px" && cs.borderTopStyle !== "none")
      item.bd = cs.borderTopWidth + " " + cs.borderTopColor;
    if (cs.backgroundImage !== "none") item.bgi = cs.backgroundImage.slice(0, 200);
    out.push(item);
  }
  return out;
})()`;

const c = await connect(port);
try {
  // 1. 备份并清空 rb-editor.* 设置，保证从默认状态采集
  const storageBackup = await c.evaluate(`(() => {
    const o = {};
    for (let i = 0; i < localStorage.length; i++) {
      const k = localStorage.key(i);
      if (k && k.startsWith("rb-editor.")) o[k] = localStorage.getItem(k);
    }
    for (const k of Object.keys(o)) localStorage.removeItem(k);
    return JSON.stringify(o);
  })()`);

  // 2. 当前参照版地址（保留端口）
  const origin = await c.evaluate(`location.origin`);
  const meta = await c.evaluate(`JSON.stringify({
    innerWidth, innerHeight, dpr: devicePixelRatio, title: document.title,
    ua: navigator.userAgent, screenW: screen.width, screenH: screen.height
  })`);
  console.log("origin =", origin, "viewport =", meta);

  const manifest = {
    createdAt: new Date().toISOString(),
    origin,
    upstreamCommit: "480e91ff24a8f3e486c0571395b17969807c389d",
    viewport: JSON.parse(meta),
    states: [],
  };

  // 3. 逐状态采集
  for (let i = 0; i < STATES.length; i++) {
    const st = STATES[i];
    const q = (st.query || `?`).replace(/\?/, "?") + (st.query ? "&" : "") + "__p=" + i;
    const url = origin + "/" + q;

    await c.send("Page.navigate", { url });
    // 等页面就绪：readyState complete + #root 有内容 + 字体加载完
    let ready = false;
    for (let k = 0; k < 120; k++) {
      await sleep(100);
      try {
        ready = await c.evaluate(`(
          document.readyState === "complete" &&
          !!document.querySelector("#root") &&
          document.querySelector("#root").childElementCount > 0 &&
          document.fonts && document.fonts.status === "loaded"
        )`);
      } catch (_) {
        ready = false;
      }
      if (ready) break;
    }
    if (!ready) throw new Error("状态 " + st.id + " 页面加载超时");
    await sleep(350);
    await c.evaluate(HELPERS);
    if (st.setup) {
      await c.evaluate(`(() => { ${st.setup}; return true; })()`);
      await sleep(st.wait ?? 250);
    }

    const shot = await c.send("Page.captureScreenshot", { format: "png", fromSurface: true });
    const pngPath = path.join(outDir, st.id + ".png");
    fs.writeFileSync(pngPath, Buffer.from(shot.result.data, "base64"));

    let layout = null;
    try {
      layout = await c.evaluate(LAYOUT_JS);
      fs.writeFileSync(
        path.join(outDir, st.id + ".layout.json"),
        JSON.stringify(layout, null, 1),
      );
    } catch (e) {
      console.warn("布局抓取失败", st.id, e.message);
    }

    manifest.states.push({
      id: st.id,
      query: st.query || "",
      setup: st.setup || "",
      png: st.id + ".png",
      layout: layout ? st.id + ".layout.json" : null,
      elements: layout ? layout.length : 0,
    });
    console.log("captured", st.id, "elements=" + (layout ? layout.length : 0));
  }

  fs.writeFileSync(path.join(outDir, "manifest.json"), JSON.stringify(manifest, null, 2));

  // 4. 恢复 localStorage
  await c.evaluate(`(() => {
    const o = JSON.parse(${JSON.stringify(storageBackup)});
    for (let i = localStorage.length - 1; i >= 0; i--) {
      const k = localStorage.key(i);
      if (k && k.startsWith("rb-editor.") && !(k in o)) localStorage.removeItem(k);
    }
    for (const k of Object.keys(o)) localStorage.setItem(k, o[k]);
    return true;
  })()`);

  console.log("DONE ->", outDir);
} finally {
  c.close();
  await sleep(50);
}