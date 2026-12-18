import { describe, it } from "vitest";
import { writeFileSync, mkdirSync } from "node:fs";
import { unzipSync } from "fflate";
import { encodeRbff } from "./rb/rbffEncode";
import { parseRbff } from "./rb/rbff";
import { encryptEntry } from "./rb/blowfish";
import { K1, K2 } from "./rb/keys";
import { chartToNotes, chartChains, chartLinks, markSim } from "./rb/toEditor";
import { assignRandomLanes } from "./rb/random";
import { buildInfoXml } from "./rb/packageWrite";
import { exportPackage } from "./rb/exportRb";
import { saveProjectFile, migrateProject, loadProjectFile } from "./rb/projFile";
import { validateChart, hasError } from "./rb/validate";
import { emptyChart, type ChartData, type Difficulty, type MNote } from "./project";
import { buildGrid, barAt } from "./grid";
import { snapTime, snapStepMs, bpmAt } from "./snap";
import { planChain } from "./chainPlan";
import { copyNotes, pasteNotes } from "./clipboard";
import { appendSlideNode, removeSlideNode, findSlideNode } from "./slideEdit";
import { hitSoundEvents, toggleSideSound } from "./hitSound";
import { notesInRect } from "./boxSelect";
import { chainCandidates } from "./chainSelect";
import { mainLaneX, topLaneX, laneCells } from "./geometry";
import {
  patchPlacement,
  applyPlacementToNote,
  speedOfNote,
  speedNumAfterDrag,
  beatsToFraction,
  formatNum,
} from "./placement";
import { upsertBpm, setBpmTimeAt, bpmRangeFromCharts, bpmEventsFromChart } from "./bpmEdit";

const hex = (b: Uint8Array) => Array.from(b).map((x) => x.toString(16).padStart(2, "0")).join("");

function makeCharts(): Record<Difficulty, ChartData> {
  const c: Record<Difficulty, ChartData> = {
    Basic: emptyChart(),
    Medium: emptyChart(180),
    Hard: emptyChart(160),
  };
  c.Hard.notes = [
    { id: "a", side: "red", lane: 2, time: 1000, kind: "note" },
    { id: "b", side: "blue", lane: 4, time: 1300, kind: "note", top: true, fly: 1800 },
    { id: "c", side: "red", lane: 1, time: 2000, kind: "long", longTime: 900, vo: true, plain: true },
    {
      id: "d",
      side: "blue",
      lane: 3,
      time: 3000,
      kind: "slide",
      slidePath: [
        { lane: 3, time: 3000 },
        { lane: 5, time: 3200 },
        { lane: 2, time: 3400 },
      ],
      slideTo: { lane: 2, time: 3400 },
    },
    { id: "e", side: "red", lane: 6, time: 4000, kind: "note", random: true, vo: true, raw: { sameTimeReflects: 5, extraFlags: 0x42 }, sim: true },
    { id: "f", side: "blue", lane: 0, time: 5000, kind: "note", fly: 3000 },
  ];
  c.Hard.chains = [["a", "b"], ["d", "f"]];
  c.Hard.bpmEvents = [
    { time: 0, bpm: 160 },
    { time: 2500, bpm: 120 },
    { time: 5000, bpm: 0.5 },
  ];
  c.Hard.links = [
    { from: "a", to: "b" },
    { from: "c", to: "d" },
  ];
  c.Hard.version = 14;
  c.Basic.notes = [{ id: "x", side: "red", lane: 0, time: 500, kind: "note" }];
  c.Basic.bpmEvents = [
    { time: 0, bpm: 120 },
    { time: 1000, bpm: 200 },
  ];
  return c;
}

describe("oracle dump", () => {
  it("dumps", async () => {
    const charts = makeCharts();
    const out: Record<string, unknown> = {};

    // blowfish
    const plains: Record<string, string> = {};
    for (const len of [1, 7, 8, 9, 37, 64]) {
      const p = new Uint8Array(len);
      for (let i = 0; i < len; i++) p[i] = (i * 37 + 11) & 0xff;
      plains[`k1_${len}`] = hex(encryptEntry(p, K1));
      plains[`k2_${len}`] = hex(encryptEntry(p, K2));
    }
    out.blowfish = plains;

    // info xml
    out.infoXml = hex(
      buildInfoXml({
        id: 999100066,
        title: "魔理沙test",
        titleHira: "まりさと",
        titleRoman: "Marisa",
        artist: "ARM(IOSYS)&<x>",
        artistHira: "",
        artistRoman: "ROM",
        bpmMin: 170,
        bpmMax: 180,
        levels: { basic: 5, medium: 9, hard: 11 },
      }),
    );

    // rbff encode
    const encHard = encodeRbff(charts.Hard, { endTime: 8000 });
    out.rbffHard = hex(encHard);
    const back = parseRbff(encHard);
    out.parsedHard = back;
    out.chainsHard = chartChains(back);
    out.linksHard = chartLinks(back);
    out.notesFromHard = chartToNotes(back, 7);
    out.simNotes = markSim(chartToNotes(back, 7));

    // random lanes
    const rnotes: MNote[] = [];
    for (let i = 0; i < 30; i++) {
      rnotes.push({
        id: `r${i}`,
        side: i % 3 === 0 ? "blue" : "red",
        lane: 0,
        time: 1000 + (i % 10) * 250 + (i >= 10 ? 50 : 0),
        kind: i % 7 === 0 ? "long" : "note",
        longTime: i % 7 === 0 ? 600 : undefined,
        random: true,
        vo: true,
      } as MNote);
    }
    rnotes.push({ id: "fx", side: "red", lane: 3, time: 1200, kind: "note" });
    out.random42 = assignRandomLanes(rnotes, 42, [["r1", "r2", "r3"]]);
    out.random7 = assignRandomLanes(rnotes, 7, []);
    out.random0 = assignRandomLanes(rnotes, 0, [["r5", "r6"]]);

    // project file
    const meta = {
      info: {
        id: 100000101,
        title: "曲名A&B",
        titleHira: "ひらがな",
        titleRoman: "Kyoku",
        artist: "Artist",
        artistHira: "あーてぃすと",
        artistRoman: "ArtistRoman",
        bpmMin: 120,
        bpmMax: 200,
        levels: { basic: 1, medium: 5, hard: 10 },
      },
      cover: new Uint8Array([9, 9, 9]),
    };
    const base = { pre: new Uint8Array([1, 2, 3]), title_b: new Uint8Array([4, 5]) };
    const proj = saveProjectFile(meta, charts, new Uint8Array([7, 7]), "bgm.m4a", base, "K2");
    out.projZip = hex(proj);
    const projFiles = unzipSync(proj);
    out.projJson = new TextDecoder().decode(projFiles["project.json"]);
    out.projKeys = Object.keys(projFiles);
    out.projLoaded = loadProjectFile(proj);
    const proj2 = saveProjectFile(meta, charts, new Uint8Array([7, 7]), "bgm.m4a", base, "K2");
    out.proj2Zip = hex(proj2);

    // migrate
    out.migrate1 = migrateProject({});
    out.migrate2 = migrateProject({
      charts: { Hard: { notes: [{ id: "n1", side: "red", lane: 0, time: 1000, kind: "note" }] } },
      audioName: "bgm.m4a",
    });
    out.migrate3 = migrateProject({
      meta: { info: { id: 123, title: "T" } },
      charts: {
        Basic: {
          notes: [],
          chains: [["a", "b"], "bad", 5],
          bpmEvents: [{ time: 0, bpm: 180 }, { time: "x", bpm: 2 }, null, { time: 500, bpm: 90 }],
          links: [{ from: "a", to: "b" }, { from: "", to: "x" }],
          version: 11,
          flyTime: -3,
        },
        Hard: { bpmEvents: [{ time: 0, bpm: 0 }], version: "14" },
      },
      keyName: "K2",
    });

    // export
    const exp = await exportPackage({
      raw: { pre: new Uint8Array([1, 2]) },
      audio: new Uint8Array([9, 9, 9]),
      meta: { info: meta.info, cover: null, coverUrl: null },
      charts,
      key: K1,
      durationMs: 60000,
    });
    out.exportZip = hex(exp);
    const expFiles = unzipSync(exp);
    out.exportKeys = Object.keys(expFiles);
    out.exportEntries = Object.fromEntries(Object.entries(expFiles).map(([k, v]) => [k, hex(v)]));
    const expNoRaw = await exportPackage({
      raw: {},
      audio: new Uint8Array([9, 9, 9]),
      meta: { info: {}, cover: null, coverUrl: null },
      charts: { Basic: emptyChart(), Medium: emptyChart(), Hard: emptyChart() },
      key: K2,
      durationMs: 0,
    });
    out.exportEmptyKeys = Object.keys(unzipSync(expNoRaw));
    out.exportEmptyZip = hex(expNoRaw);

    // validate
    const badChart: ChartData = {
      notes: [
        { id: "a", side: "red", lane: 0, time: -5, kind: "note" },
        { id: "a", side: "red", lane: 9, time: 1000, kind: "note", top: true, random: true, vo: true },
        { id: "b", side: "red", lane: 0, time: 1000, kind: "long", longTime: 0 },
        { id: "c", side: "red", lane: 0, time: 2000, kind: "long", longTime: 40000 },
        { id: "s", side: "blue", lane: 0, time: 3000, kind: "slide", slidePath: [{ lane: 0, time: 3000 }, { lane: 9, time: 2900 }] },
        { id: "d", side: "red", lane: 1, time: 2500, kind: "note" },
      ],
      chains: [["a", "b"], ["a", "zz"], ["d"]],
      bpmEvents: [{ time: -1, bpm: 0 }],
      links: [
        { from: "a", to: "zz" },
        { from: "a", to: "a" },
        { from: "a", to: "b" },
      ],
      version: 14,
      flyTime: 2400,
    };
    const badIssues = validateChart(badChart);
    out.validateBad = badIssues;
    out.validateBadHasError = hasError(badIssues);

    // grid / snap
    const evs = [
      { time: 0, bpm: 120 },
      { time: 3500, bpm: 180 },
      { time: 8000, bpm: 0 },
      { time: 12000, bpm: 90 },
    ];
    out.grid = buildGrid({ events: evs, quant: 16, zoom: 1, from: 0, to: 20000, judgeY: 300, pxPerMs: 76 / 500, endTime: 20000 });
    out.grid2 = buildGrid({ events: evs, quant: 12, zoom: 0.25, from: 500, to: 20000, judgeY: 0, pxPerMs: 0.01, endTime: 16000 });
    out.gridEmpty = buildGrid({ events: [], quant: 16, zoom: 1, from: -100, to: 3000, judgeY: 0, pxPerMs: 0.15, endTime: 0 });
    out.bars = evs.map((e) => [e.time, barAt(evs, e.time), barAt(evs, e.time + 1)]);
    out.snap = {
      bpm: evs.map((e) => bpmAt(evs, e.time)),
      step: snapStepMs(evs, 1000, 16),
      snaps: [130, 160, 4040, 7900, 12050].map((t) => snapTime(evs, t, 16)),
    };

    // chain / clipboard / slide / hit sound / select
    const nc: MNote[] = [
      { id: "a", side: "red", lane: 2, time: 1000, kind: "note" },
      { id: "b", side: "red", lane: 2, time: 1200, kind: "note", random: true },
      { id: "c", side: "blue", lane: 4, time: 1300, kind: "note", random: true },
      { id: "d", side: "red", lane: 5, time: 1400, kind: "note", random: true },
      { id: "sl", side: "blue", lane: 1, time: 900, kind: "slide", slidePath: [{ lane: 1, time: 900 }, { lane: 3, time: 1100 }], slideTo: { lane: 3, time: 1100 } },
    ];
    out.planChain1 = planChain(nc, ["d", "a", "b", "zz"]);
    out.planChain2 = planChain(nc, ["a", "d"]);
    const clip = copyNotes(nc, ["a", "b", "sl"], [{ from: "a", to: "b" }, { from: "a", to: "sl" }], [["a", "b"], ["b", "sl"], ["a", "zz"]]);
    out.clip = clip;
    out.paste = pasteNotes(clip!, 5000, (i) => `p${i}`, 2);
    out.slideAppend = appendSlideNode(nc[4], 5, 1000);
    out.slideRemove0 = removeSlideNode(appendSlideNode(nc[4], 5, 1000), 0);
    out.slideRemove1 = removeSlideNode(appendSlideNode(nc[4], 5, 1000), 1);
    out.findSlide = [findSlideNode(nc[4], 3, 1110, 40), findSlideNode(nc[4], 3, 1300, 40)];
    out.hitSoundRed = hitSoundEvents(nc, "red");
    out.hitSoundBlue = hitSoundEvents(nc, "blue");
    out.hitSoundNull = hitSoundEvents(nc, null);
    out.toggle = [toggleSideSound({ red: false, blue: false }, "red"), toggleSideSound({ red: true, blue: false }, "blue"), toggleSideSound({ red: false, blue: true }, "blue")];
    out.box = notesInRect(nc, { x1: 0, x2: 2000, fromTime: 0, toTime: 2000 }).map((n) => n.id);
    out.boxSplit = notesInRect(nc, { x1: mainLaneX("red", 0, "split"), x2: mainLaneX("red", 6, "split"), fromTime: 0, toTime: 2000 }, "split").map((n) => n.id);
    out.chainCand = chainCandidates(nc, { side: "red", top: false, x1: mainLaneX("red", 2), x2: mainLaneX("red", 2), fromTime: 0, toTime: 2000 }).map((n) => n.id);
    out.lanesX = {
      cellsRed: laneCells("red", "classic"),
      cellsBlue: laneCells("blue", "classic"),
      cellsSplit: laneCells("red", "split"),
      mainRed: [0, 1, 2, 3, 4, 5, 6].map((i) => mainLaneX("red", i)),
      mainBlue: [0, 1, 2, 3, 4, 5, 6].map((i) => mainLaneX("blue", i)),
      topRed: [0, 1, 2].map((i) => topLaneX("red", i)),
      topBlue: [0, 1, 2].map((i) => topLaneX("blue", i)),
      splitMain: [0, 1, 2, 3, 4, 5, 6].map((i) => mainLaneX("red", i, "split")),
      splitTop: [0, 1, 2].map((i) => topLaneX("blue", i, "split")),
    };

    // placement / bpm edit
    out.placement = [
      patchPlacement({ num: 5, den: 4, vo: false, random: false }, { den: 3 }),
      patchPlacement({ num: 5, den: 4, vo: true, random: true }, { vo: false }),
      applyPlacementToNote({ vo: false, random: false, top: true, lane: 3 }, { random: true }),
      speedOfNote({ time: 1000, fly: 2000 }, evs, 2400, 8),
      speedOfNote({ time: 1000 }, evs, 2400),
      speedNumAfterDrag(5, 80, -80),
      speedNumAfterDrag(0.5, 0, 40),
      beatsToFraction(5.25),
      beatsToFraction(5.1),
      formatNum(5.1),
      formatNum(5.12345),
    ];
    const be = [{ time: 0, bpm: 150 }, { time: 1000, bpm: 180 }, { time: 2000, bpm: 120 }];
    out.bpmEdit = {
      upsert: upsertBpm(be, 1000.4, 90.12345),
      upsertNew: upsertBpm(be, 1500.6, 200),
      set: [setBpmTimeAt(be, 1, 5000), setBpmTimeAt(be, 1, -50), setBpmTimeAt(be, 0, -100)],
      range: bpmRangeFromCharts(charts),
      fromChart: bpmEventsFromChart(150, [{ time: 500, bpm: 150 }, { time: 100, bpm: 180 }]),
    };

    const dir = "E:\\000 app\\RB_editer\\native\\parity\\p2\\fixtures";
    mkdirSync(dir, { recursive: true });
    writeFileSync(dir + "\\oracle.json", JSON.stringify(out, null, 0));
  });
});