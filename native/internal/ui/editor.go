package ui

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
)

// ── 撤销 / 重做 ─────────────────────────────────────────────────────────

type chartSnapshot struct {
	Notes      []chart.MNote
	Chains     [][]string
	BPMEvents  []chart.BpmEvent
	Meters     []chart.MeterEvent
	Links      []chart.Link
	FlyTime    float64
	Version   float64
	OffsetMS  float64 // 谱面 offset：谱面时间 0 对应的音频毫秒（默认 1500）
}

type historyState struct {
	past   []chartSnapshot
	future []chartSnapshot
}

func cloneNote(n chart.MNote) chart.MNote {
	out := n
	if n.Top != nil {
		out.Top = chart.Bool(*n.Top)
	}
	if n.LongTime != nil {
		out.LongTime = chart.Num(*n.LongTime)
	}
	if n.Sim != nil {
		out.Sim = chart.Bool(*n.Sim)
	}
	if n.Random != nil {
		out.Random = chart.Bool(*n.Random)
	}
	if n.Vo != nil {
		out.Vo = chart.Bool(*n.Vo)
	}
	if n.Fly != nil {
		out.Fly = chart.Num(*n.Fly)
	}
	if n.Plain != nil {
		out.Plain = chart.Bool(*n.Plain)
	}
	if n.SlideTo != nil {
		p := *n.SlideTo
		out.SlideTo = &p
	}
	if n.SlidePath != nil {
		out.SlidePath = make([]chart.SlidePoint, len(n.SlidePath))
		copy(out.SlidePath, n.SlidePath)
	}
	if n.Raw != nil {
		r := *n.Raw
		out.Raw = &r
	}
	return out
}

func cloneNotes(src []chart.MNote) []chart.MNote {
	if src == nil {
		return nil
	}
	out := make([]chart.MNote, len(src))
	for i := range src {
		out[i] = cloneNote(src[i])
	}
	return out
}

func cloneGroups(src [][]string) [][]string {
	if src == nil {
		return nil
	}
	out := make([][]string, len(src))
	for i, g := range src {
		out[i] = append([]string(nil), g...)
	}
	return out
}

func (a *App) snapshot() chartSnapshot {
	return chartSnapshot{
		Notes:      cloneNotes(a.State.Notes),
		Chains:     cloneGroups(a.State.Chains),
		BPMEvents:  append([]chart.BpmEvent(nil), a.State.BPMEvents...),
		Meters:     append([]chart.MeterEvent(nil), a.State.Meters...),
		Links:      append([]chart.Link(nil), a.State.Links...),
		FlyTime:    a.State.FlyTime,
		Version:    a.State.Version,
		OffsetMS:   a.State.Lead,
	}
}

func (a *App) restore(s chartSnapshot) {
	a.State.Notes = cloneNotes(s.Notes)
	a.State.Chains = cloneGroups(s.Chains)
	a.State.BPMEvents = append([]chart.BpmEvent(nil), s.BPMEvents...)
	a.State.Meters = append([]chart.MeterEvent(nil), s.Meters...)
	a.State.Links = append([]chart.Link(nil), s.Links...)
	a.State.FlyTime = s.FlyTime
	a.State.Version = s.Version
	oldLead := a.State.Lead
	a.State.Lead = s.OffsetMS
	a.applyLeadChange(oldLead)
}

func (a *App) hist() *historyState {
	if a.history == nil {
		a.history = make(map[chart.Difficulty]*historyState)
	}
	h := a.history[a.State.Difficulty]
	if h == nil {
		h = &historyState{}
		a.history[a.State.Difficulty] = h
	}
	return h
}

// touch 记录一次可撤销的修改；同一个 key 的连续修改（拖动）合并成一步。
func (a *App) touch(key string, force bool) {
	now := time.Now()
	if !force && a.lastTouchKey == key && now.Sub(a.lastTouchAt) < 700*time.Millisecond {
		a.lastTouchAt = now
		return
	}
	a.lastTouchKey, a.lastTouchAt = key, now
	h := a.hist()
	h.past = append(h.past, a.snapshot())
	if len(h.past) > 200 {
		h.past = h.past[1:]
	}
	h.future = nil
	a.State.Dirty = true
}

func (a *App) Undo() bool {
	h := a.hist()
	if len(h.past) == 0 {
		return false
	}
	prev := h.past[len(h.past)-1]
	h.past = h.past[:len(h.past)-1]
	h.future = append(h.future, a.snapshot())
	a.restore(prev)
	return true
}

func (a *App) Redo() bool {
	h := a.hist()
	if len(h.future) == 0 {
		return false
	}
	next := h.future[len(h.future)-1]
	h.future = h.future[:len(h.future)-1]
	h.past = append(h.past, a.snapshot())
	a.restore(next)
	return true
}

func newNoteID() string {
	return "e" + strconv.FormatInt(time.Now().UnixMilli(), 36) + strconv.FormatInt(int64(rand.Intn(46656)), 36)
}

func (a *App) noteIndex(id string) int {
	for i := range a.State.Notes {
		if a.State.Notes[i].ID == id {
			return i
		}
	}
	return -1
}

func (a *App) noteByID(id string) *chart.MNote {
	if i := a.noteIndex(id); i >= 0 {
		return &a.State.Notes[i]
	}
	return nil
}

// ── 选择 / 剪贴板 ───────────────────────────────────────────────────────

func (a *App) selectNote(id string, additive bool) {
	a.State.Selected = chart.ToggleSelection(a.State.Selected, id, additive)
}

func (a *App) selectMany(ids []string, additive bool) {
	if !additive {
		a.State.Selected = append([]string(nil), ids...)
		return
	}
	seen := make(map[string]bool, len(a.State.Selected))
	out := append([]string(nil), a.State.Selected...)
	for _, id := range a.State.Selected {
		seen[id] = true
	}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	a.State.Selected = out
}

func (a *App) clearSelection() {
	if len(a.State.Selected) > 0 {
		a.State.Selected = nil
	}
}

func (a *App) deleteSelected() {
	ids := a.State.Selected
	if len(ids) == 0 {
		return
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	a.touch("rmmany:"+strings.Join(ids, ","), true)
	notes := make([]chart.MNote, 0, len(a.State.Notes))
	for _, n := range a.State.Notes {
		if !set[n.ID] {
			notes = append(notes, n)
		}
	}
	a.State.Notes = notes
	links := make([]chart.Link, 0, len(a.State.Links))
	for _, l := range a.State.Links {
		if !set[l.From] && !set[l.To] {
			links = append(links, l)
		}
	}
	a.State.Links = links
	a.State.Chains = chart.WithoutIDsInGroups(a.State.Chains, ids, 2)
	a.State.Selected = nil
}

func (a *App) copySelection() {
	clip := chart.CopyNotes(a.State.Notes, a.State.Selected, a.State.Links, a.State.Chains)
	if clip == nil {
		return
	}
	a.clip = clip
}

func (a *App) pasteClipboard() {
	clip := a.clip
	if clip == nil {
		return
	}
	base := math.Round(a.State.Now)
	// 与上游 Date.now().toString(36) 同格式；脚本/快速连续粘贴可能落在同一毫秒，这里保证严格递增避免 ID 碰撞
	ms := time.Now().UnixMilli()
	if ms <= a.lastStampMs {
		ms = a.lastStampMs + 1
	}
	a.lastStampMs = ms
	stamp := strconv.FormatInt(ms, 36)
	out := chart.PasteNotes(clip, base, func(i int) string { return "v" + stamp + strconv.Itoa(i) }, 0)
	a.touch("paste:"+stamp, true)
	a.State.Notes = append(a.State.Notes, out.Notes...)
	a.State.Links = append(a.State.Links, out.Links...)
	for _, g := range out.Chains {
		if len(g) >= 2 {
			a.State.Chains = append(a.State.Chains, g)
		}
	}
	a.State.Selected = make([]string, len(out.Notes))
	for i, n := range out.Notes {
		a.State.Selected[i] = n.ID
	}
}

// ── 音符 / 链 / 连线 / BPM / Slide ──────────────────────────────────────

func (a *App) addNote(n chart.MNote) {
	a.touch("add:"+n.ID, true)
	a.State.Notes = append(a.State.Notes, n)
}

// updateNote 修改一颗音符（同一 key 的连续拖动 700ms 内合并为一步撤销）。
func (a *App) updateNote(id string, fn func(n *chart.MNote)) {
	idx := a.noteIndex(id)
	if idx < 0 {
		return
	}
	a.touch("upd:"+id, false)
	fn(&a.State.Notes[idx])
}

func (a *App) removeNote(id string) {
	if a.noteIndex(id) < 0 {
		return
	}
	a.touch("rm:"+id, true)
	notes := make([]chart.MNote, 0, len(a.State.Notes)-1)
	for _, n := range a.State.Notes {
		if n.ID != id {
			notes = append(notes, n)
		}
	}
	a.State.Notes = notes
	sel := a.State.Selected[:0]
	for _, x := range a.State.Selected {
		if x != id {
			sel = append(sel, x)
		}
	}
	a.State.Selected = sel
	links := make([]chart.Link, 0, len(a.State.Links))
	for _, l := range a.State.Links {
		if l.From != id && l.To != id {
			links = append(links, l)
		}
	}
	a.State.Links = links
	chains := make([][]string, 0, len(a.State.Chains))
	for _, g := range a.State.Chains {
		ng := make([]string, 0, len(g))
		for _, x := range g {
			if x != id {
				ng = append(ng, x)
			}
		}
		if len(ng) >= 2 {
			chains = append(chains, ng)
		}
	}
	a.State.Chains = chains
}

func (a *App) addChain(group []string, relane map[string]float64) {
	a.touch("chain:"+strings.Join(group, ","), true)
	if len(relane) > 0 {
		for i := range a.State.Notes {
			if lane, ok := relane[a.State.Notes[i].ID]; ok {
				a.State.Notes[i].Lane = lane
			}
		}
	}
	a.State.Chains = chart.AddChain(a.State.Chains, group, 2)
}

func (a *App) removeChain(index int) {
	if index < 0 || index >= len(a.State.Chains) {
		return
	}
	a.touch("rmchain:"+strconv.Itoa(index), true)
	chains := make([][]string, 0, len(a.State.Chains)-1)
	chains = append(chains, a.State.Chains[:index]...)
	chains = append(chains, a.State.Chains[index+1:]...)
	a.State.Chains = chains
}

func (a *App) addLink(from, to string) {
	a.touch("link:"+from+":"+to, true)
	for _, l := range a.State.Links {
		if l.From == from && l.To == to {
			return
		}
	}
	a.State.Links = append(a.State.Links, chart.Link{From: from, To: to})
}

func (a *App) removeLinks(keys []string) {
	if len(keys) == 0 {
		return
	}
	set := make(map[string]bool, len(keys))
	for _, k := range keys {
		set[k] = true
	}
	a.touch("rmlink:"+strings.Join(keys, ","), true)
	links := make([]chart.Link, 0, len(a.State.Links))
	for _, l := range a.State.Links {
		if !set[l.From+"-"+l.To] {
			links = append(links, l)
		}
	}
	a.State.Links = links
}

func jsNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func (a *App) addBpm(t, bpm float64) {
	a.touch("bpm:"+jsNum(t), true)
	a.State.BPMEvents = chart.UpsertBpm(a.State.BPMEvents, t, bpm)
}

func (a *App) removeBpm(t float64) {
	a.touch("bpmrm:"+jsNum(t), true)
	a.State.BPMEvents = chart.RemoveBpmAt(a.State.BPMEvents, t, 1)
}

func (a *App) moveBpm(index int, t float64) {
	a.touch("bpmmove:"+strconv.Itoa(index), false)
	a.State.BPMEvents = chart.SetBpmTimeAt(a.State.BPMEvents, index, t)
}

func (a *App) addSlideNode(id string, lane, t float64) {
	if a.noteIndex(id) < 0 {
		return
	}
	a.touch("slide:"+id+":"+strconv.FormatInt(int64(math.Round(t)), 10), true)
	a.updateSlide(id, func(n chart.MNote) chart.MNote { return chart.AppendSlideNode(n, lane, t) })
}

func (a *App) removeSlideNode(id string, index int) {
	if a.noteIndex(id) < 0 {
		return
	}
	a.touch("slidecut:"+id+":"+strconv.Itoa(index), true)
	a.updateSlide(id, func(n chart.MNote) chart.MNote { return chart.RemoveSlideNode(n, index) })
}

func (a *App) updateSlide(id string, fn func(chart.MNote) chart.MNote) {
	for i := range a.State.Notes {
		if a.State.Notes[i].ID == id {
			a.State.Notes[i] = fn(a.State.Notes[i])
			return
		}
	}
}

// patchPlace 应用工具栏的放置参数修改，并同步到已选音符。
func (a *App) patchPlace(patch chart.PlacementPatch) {
	a.State.Place = chart.PatchPlacement(a.State.Place, patch)
	ids := a.State.Selected
	if len(ids) == 0 {
		return
	}
	touchesSpeed := patch.Num != nil
	touchesNote := patch.Vo != nil || patch.Random != nil || patch.JustReflec != nil || touchesSpeed
	if !touchesNote {
		return
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	a.touch("place:"+strings.Join(ids, ","), true)
	den := a.State.Place.Den
	for i := range a.State.Notes {
		n := &a.State.Notes[i]
		if !set[n.ID] {
			continue
		}
		if patch.Vo != nil || patch.Random != nil || patch.JustReflec != nil {
			*n = chart.ApplyPlacementToNote(*n, chart.NotePlacementPatch{Vo: patch.Vo, Random: patch.Random, JustReflec: patch.JustReflec})
		}
		if patch.Num != nil {
			n.Fly = chart.Num(chart.FractionToMs(*patch.Num, den, chart.BpmAt(a.State.BPMEvents, n.Time)))
		}
	}
}

func (a *App) reshuffle() {
	a.State.RandSeed++
	a.touch("reshuffle:"+strconv.Itoa(a.State.RandSeed), true)
	a.State.Notes = rb.AssignRandomLanes(a.State.Notes, a.State.RandSeed, a.State.Chains)
}

func (a *App) setTool(t Tool) {
	a.State.Tool = t
	if t != ToolSlide {
		a.slideStart = nil
		a.hasSlidePos = false
	}
	if t != ToolSpeed {
		a.speedDrag = nil
	}
	if t != ToolReflect {
		// 反射高亮只在反射工具下有意义（上游在 mousemove 清空，这里切换时同步清掉）
		a.hoverLinks = nil
	}
}

func joinIDs(ids []string) string { return strings.Join(ids, ",") }

var _ = fmt.Sprintf
