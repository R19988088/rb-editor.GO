import { describe, it } from "vitest";
import { writeFileSync, mkdirSync } from "node:fs";
import { analyzeBands, downsample, AURORA_DEFAULTS } from "./spectrum";
import { buildWaveform } from "./waveform";

/**
 * P3 音频可视化数据对拍夹具生成器。
 * 用法：把本文件临时复制为 web-src/src/parity_audio.test.ts，
 * 在 web-src 下执行 `npx vitest run src/parity_audio.test.ts`，生成
 * native/parity/p3/fixtures/audio-oracle.json，然后运行 Go 侧
 * `go test ./internal/audio/ -run Oracle -v` 对拍。
 *
 * 采样用纯整数 LCG 生成，保证 Go 侧能逐位复现同一个 Float32Array。
 */

function makeSamples(n: number, sr: number): Float32Array {
  const s = new Float32Array(n);
  let x = 123456789 >>> 0;
  const sqPeriod = Math.max(1, Math.floor(sr / 110));
  for (let i = 0; i < n; i++) {
    x = (Math.imul(x, 1664525) + 1013904223) >>> 0;
    const noise = (x / 4294967296) * 2 - 1;
    const sq = Math.floor(i / sqPeriod) % 2 === 0 ? 0.6 : -0.5;
    const tone = Math.sin((2 * Math.PI * 180 * i) / sr) * 0.2;
    s[i] = noise * 0.45 + sq * 0.35 + tone;
  }
  return s;
}

function fakeBuffer(samples: Float32Array, sr: number): AudioBuffer {
  return {
    length: samples.length,
    duration: samples.length / sr,
    sampleRate: sr,
    numberOfChannels: 1,
    getChannelData: () => samples,
  } as unknown as AudioBuffer;
}

describe("P3 audio oracle", () => {
  it("writes waveform + spectrum fixtures", () => {
    const cases = [
      { name: "sr44100_2s", sr: 44100, n: 88200, buckets: 0 },
      { name: "sr44100_explicit123", sr: 44100, n: 88200, buckets: 123 },
      { name: "sr12000_1s", sr: 12000, n: 12000, buckets: 0 },
      { name: "sr8000_short", sr: 8000, n: 300, buckets: 0 },
    ];
    const out: Record<string, unknown> = {
      defaults: AURORA_DEFAULTS,
      cases: {},
    };
    const casesOut: Record<string, unknown> = {};
    for (const c of cases) {
      const samples = makeSamples(c.n, c.sr);
      const wf = buildWaveform(fakeBuffer(samples, c.sr), c.buckets);
      const factor = Math.max(1, Math.round(c.sr / 12000));
      const mono = downsample(samples, factor);
      const spec = analyzeBands(mono, c.sr / factor);
      casesOut[c.name] = {
        sr: c.sr,
        n: c.n,
        buckets: c.buckets,
        waveform: wf
          ? { data: Array.from(wf.data), duration: wf.duration }
          : null,
        factor,
        monoLength: mono.length,
        spectrum: {
          hopSeconds: spec.hopSeconds,
          frames: spec.frames,
          color: Array.from(spec.color),
          energy: Array.from(spec.energy),
          reference: spec.reference,
        },
      };
    }
    out.cases = casesOut;

    const dir = "E:\\000 app\\RB_editer\\native\\parity\\p3\\fixtures";
    mkdirSync(dir, { recursive: true });
    writeFileSync(dir + "\\audio-oracle.json", JSON.stringify(out));
  });
});