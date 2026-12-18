// 命令行小工具：
//   node cdp-cli.mjs [--port 9333] eval "<js 表达式>"
//   node cdp-cli.mjs [--port 9333] shot <out.png>
import fs from "node:fs";
import { connect, sleep } from "./cdp.mjs";

const portIdx = process.argv.indexOf("--port");
const port = portIdx >= 0 ? Number(process.argv[portIdx + 1]) : 9333;
const rest = process.argv.slice(2).filter((a, i, arr) => a !== "--port" && arr[i - 1] !== "--port");
const cmd = rest[0];

const c = await connect(port);
try {
  if (cmd === "eval") {
    const v = await c.evaluate(rest[1]);
    console.log(typeof v === "string" ? v : JSON.stringify(v, null, 2));
  } else if (cmd === "shot") {
    const r = await c.send("Page.captureScreenshot", { format: "png", fromSurface: true });
    fs.writeFileSync(rest[1], Buffer.from(r.result.data, "base64"));
    console.log("saved", rest[1], fs.statSync(rest[1]).size);
  } else {
    console.error("用法: cdp-cli.mjs [--port N] eval <expr> | shot <out.png>");
    process.exitCode = 2;
  }
} finally {
  c.close();
  await sleep(30);
}