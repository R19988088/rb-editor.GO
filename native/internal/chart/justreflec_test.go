package chart

import (
	"encoding/json"
	"testing"
)

func TestJustReflecPlacementAndJSON(t *testing.T) {
	if !(&MNote{Kind: KindNote, JustReflec: Bool(true)}).IsJustReflec() {
		t.Fatal("普通音符应识别 isJustReflec")
	}
	if (&MNote{Kind: KindNote, Top: Bool(true), JustReflec: Bool(true)}).IsJustReflec() {
		t.Fatal("TOP 音符不应识别为 JustReflec")
	}
	if (&MNote{Kind: KindLong, JustReflec: Bool(true)}).IsJustReflec() {
		t.Fatal("长按不应识别为 JustReflec")
	}
	if (&MNote{Kind: KindSlide, JustReflec: Bool(true)}).IsJustReflec() {
		t.Fatal("滑条不应识别为 JustReflec")
	}

	// 开启 JustReflec 会关闭随机轨道；开启随机轨道则关闭 JustReflec。
	got := PatchPlacement(Placement{Num: 5, Den: 4, Vo: true, Random: true}, PlacementPatch{JustReflec: Bool(true)})
	if !got.JustReflec || got.Random {
		t.Fatalf("PatchPlacement(just=true): %+v", got)
	}
	got = PatchPlacement(Placement{Num: 5, Den: 4, Vo: true, JustReflec: true}, PlacementPatch{Random: Bool(true)})
	if got.JustReflec || !got.Random {
		t.Fatalf("PatchPlacement(random=true): %+v", got)
	}

	n := MNote{Kind: KindNote, Vo: Bool(true), Random: Bool(true)}
	n = ApplyPlacementToNote(n, NotePlacementPatch{JustReflec: Bool(true)})
	if !n.IsJustReflec() || n.IsRandom() {
		t.Fatalf("ApplyPlacementToNote: %+v", n)
	}
	// 长按/滑条/TOP 清除残留的 JustReflec。
	long := MNote{Kind: KindLong, JustReflec: Bool(false)}
	long = ApplyPlacementToNote(long, NotePlacementPatch{JustReflec: Bool(true)})
	if long.JustReflec != nil {
		t.Fatalf("长按不应保留 JustReflec: %+v", long)
	}

	// 工程 JSON 字段名使用官方 chart JSON 的 isJustReflec，往返不丢失。
	raw, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	var back MNote
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !back.IsJustReflec() {
		t.Fatalf("JSON 往返丢失 isJustReflec: %s", raw)
	}
}
