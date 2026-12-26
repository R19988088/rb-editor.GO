package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"rbeditor/internal/audio"
	"rbeditor/internal/chart"
	"rbeditor/internal/rb"
	"rbeditor/internal/render"
	"rbeditor/internal/win32"
)

// ── P7 文件外壳：新建 / 导入 .rb / 打开工程 / 保存工程 / 导出 .rb / 设置持久化 ──

const appTitle = "RB谱面编辑器"

// projectState 是当前工程的文件侧状态（与网页版 App.tsx 里的 meta/pkgRef/baseRef/keyNameRef/
// audioBytesRef/audioNameRef 对应）。
type projectState struct {
	meta       rb.ProjectMeta
	raw        *rb.OrderedBytes // 导入 .rb 时的完整原始包（导出时优先复用）
	base       *rb.OrderedBytes // 只保留 COPY_ONLY_ENTRIES 的条目，随工程保存
	keyName    string           // "K1" / "K2"
	audioBytes []byte
	audioName  string
	audioPath  string // 音频来源路径（拖入/手输；仅会话内记忆，工程内仍嵌入音频字节）
	lastDir    string // 最近一次打开/保存所在目录（仅会话内记忆）
	lastRuby   string
	projPath   string // 当前已加载/已保存的 .rbproj 路径；Ctrl+S 直接写回这里
}

type audioResult struct {
	loaded *audio.LoadedAudio
	err    error
	// gameAudio 是当原始音频不符合游戏客户端格式（M4A AAC-LC 44.1kHz 立体声 mp42）时，
	// 后台转码得到的游戏兼容 M4A 字节；原始音频已合规时为 nil。
	gameAudio []byte
}

// audioResultSlot 保存后台解码+分析的最新结果（单槽 + epoch，丢弃过期结果）。
type audioResultSlot struct {
	mu    sync.Mutex
	epoch int
	has   bool
	res   audioResult
}

// ── 生命周期挂接 ────────────────────────────────────────────────────────

// AttachWindow 记录窗口句柄（文件对话框、确认框的 owner）。
func (a *App) AttachWindow(hwnd uintptr) { a.hwnd = hwnd }

// AttachEngine 挂接音频引擎，并把当前设置/谱面同步进去。
func (a *App) AttachEngine(eng *audio.Engine) {
	a.engine = eng
	if eng != nil {
		a.pushSettingsToEngine()
		eng.SetNotes(a.currentNotes())
	}
}

func sideSoundOf(st map[chart.Side]bool) chart.SideSound {
	return chart.SideSound{Red: st[chart.SideRed], Blue: st[chart.SideBlue]}
}

func (a *App) pushSettingsToEngine() {
	if a.engine == nil {
		return
	}
	a.engine.SetVolumes(a.State.MusicVol, a.State.HitVol)
	a.engine.SetDelay(int(math.Round(a.State.Delay)))
	a.engine.SetRate(a.State.Rate)
	a.engine.SetHitSound(sideSoundOf(a.State.HitSound))
	// 有效音频偏移 = 谱面 offset（Lead，每难度）+ 偏移补偿（Delay，额外）。
	a.engine.SetLead(a.State.Lead)
}

// refreshDuration 按音频原始总长与当前难度的谱面 offset 重算时间轴总时长（无音频时不改）。
func (a *App) refreshDuration() {
	if a.State.AudioMS > 0 {
		a.State.Duration = math.Max(0, a.State.AudioMS-a.State.Lead)
	}
}

// effectiveAudioOffsetMS 是有效音频偏移：谱面 offset（Lead）+ 偏移补偿（Delay，取整 ms）。
func (a *App) effectiveAudioOffsetMS() float64 {
	return a.State.Lead + math.Round(a.State.Delay)
}

// minNowMS 是编辑器/播放允许的最早谱面时间。有音频时允许滚到音频 0 对应的谱面时间
// （即 total offset 之前），这样调节 offset 后仍能查看/播放 offset 前面的音频。
func (a *App) minNowMS() float64 {
	if a.State.HasAudio {
		if off := a.effectiveAudioOffsetMS(); off > 0 {
			return -off
		}
	}
	return 0
}

// clampNowMS 把谱面时间夹到可播放范围 [minNowMS, Duration]（无音频时长时不设上限）。
func (a *App) clampNowMS(v float64) float64 {
	lo := a.minNowMS()
	if v < lo {
		v = lo
	}
	if a.State.Duration > 0 && v > a.State.Duration {
		v = a.State.Duration
	}
	return v
}

// applyLead 把当前谱面 offset 同步到引擎并重算时长（不记撤销、不改 Dirty）。
func (a *App) applyLead() {
	a.refreshDuration()
	if a.engine != nil {
		a.engine.SetLead(a.State.Lead)
	}
}

// applyLeadChange 在偏移修改后保持音频在屏幕/输出中的位置不变：
// 有效音频位置 = Now + Lead + Delay，所以 Lead 变化 Δ 时令 Now -= Δ，
// 波形（按 Now+Lead+Delay 取样）原地不动，只让谱面网格/音符/黄色 BPM 线相对音频移动。
// 旧值 oldLead 由调用方在改 State.Lead 之前保存。
func (a *App) applyLeadChange(oldLead float64) {
	newLead := a.State.Lead
	delta := newLead - oldLead
	a.refreshDuration()
	if delta != 0 && a.State.HasAudio {
		a.State.Now = a.clampNowMS(a.State.Now - delta)
	}
	if a.engine != nil {
		a.engine.SetLead(newLead)
		if delta != 0 && a.State.HasAudio {
			a.engine.Seek(a.State.Now)
			a.State.Playing = a.engine.State().Playing
			a.State.Now = a.engine.NowMS()
		}
	}
}

// exportBaseDurationMs 是导出时算音频尾部用的时长：音频原始总长 − 1500（客户端固定提前量）；
// 导出会按各难度自身的 offset 平移音符/BPM 时间（rb.ExportPackage）。
func (a *App) exportBaseDurationMs() float64 {
	if a.State.AudioMS > 0 {
		return math.Max(0, a.State.AudioMS-audio.ClientLeadMS)
	}
	return a.State.Duration
}

// diffOffsetValue 返回某个难度当前的谱面 offset（时间 0 对应的音频毫秒）。
func (a *App) diffOffsetValue(d chart.Difficulty) float64 {
	if d == a.State.Difficulty {
		return a.State.Lead
	}
	if s, ok := a.diffStore[d]; ok {
		return s.OffsetMS
	}
	return chart.DefaultOffsetMS
}

// setDifficultyOffset 设置某个难度的谱面 offset（不设上下限，取整到 1 ms）。
// 当前难度会同步引擎/时长/波形；其它难度只写存档。
// 拖拽顶部难度页签时调用；当前难度进撤销栈由调用方负责。
func (a *App) setDifficultyOffset(d chart.Difficulty, v float64) {
	v = chart.ClampOffset(v)
	if d == a.State.Difficulty {
		if a.State.Lead == v {
			return
		}
		old := a.State.Lead
		a.State.Lead = v
		a.State.Dirty = true
		a.applyLeadChange(old)
		return
	}
	s, ok := a.diffStore[d]
	if !ok {
		s = snapshotOfChart(chart.EmptyChart(150))
	}
	if s.OffsetMS == v {
		return
	}
	s.OffsetMS = v
	a.diffStore[d] = s
	a.State.Dirty = true
}

// setChartOffset 在右侧栏「谱面 offset」输入框提交时调用：把当前难度的谱面 offset 设为 v
// （不设上下限，取整到 1ms），整次提交记一步可撤销的编辑。
func (a *App) setChartOffset(v float64) {
	v = chart.ClampOffset(v)
	if a.State.Lead == v {
		return
	}
	a.touch("rpoffset", true)
	a.setDifficultyOffset(a.State.Difficulty, v)
}

func (a *App) engineSetNotes() {
	if a.engine != nil {
		a.engine.SetNotes(a.currentNotes())
	}
}

func (a *App) currentNotes() []chart.MNote {
	out := make([]chart.MNote, len(a.State.Notes))
	copy(out, a.State.Notes)
	return out
}

// stopPlayback 停止播放并把时钟归零（对应上游 stopPlayback）。
func (a *App) stopPlayback() {
	if a.engine != nil {
		a.engine.StopPlayback()
	}
	a.State.Playing = false
}

// setNow 直接改播放头并同步到引擎（引擎滚动刷新）；有音频时允许滚到 offset 之前的音频区。
func (a *App) setNow(t float64) {
	t = a.clampNowMS(t)
	if a.engine != nil {
		a.engine.ScrollTo(t)
	}
	a.State.Now = t
}

// nudgeNow 方向键微调（对应 nudge，播放中有 80ms 防抖 resync，暂停时保留在播放起点直到重播）。
func (a *App) nudgeNow(delta float64) {
	if a.engine != nil {
		a.engine.Nudge(delta)
		a.State.Now = a.engine.NowMS()
		return
	}
	a.State.Now = a.clampNowMS(a.State.Now + delta)
}

// ── 谱面/元信息搬运 ─────────────────────────────────────────────────────

func snapshotOfChart(c *chart.ChartData) chartSnapshot {
	if c == nil {
		c = chart.EmptyChart(150)
	}
	return chartSnapshot{
		Notes:     cloneNotes(c.Notes),
		Chains:    cloneGroups(c.Chains),
		BPMEvents: append([]chart.BpmEvent(nil), c.BpmEvents...),
		Meters:    append([]chart.MeterEvent(nil), c.Meters...),
		Links:     append([]chart.Link(nil), c.Links...),
		FlyTime:   c.FlyTime,
		Version:   c.Version,
		OffsetMS:  chart.ChartOffset(c),
	}
}

// chartDataOfSnapshot 把快照转回 ChartData；offset 为默认 1500 时不写字段（保持工程 JSON 精简）。
func chartDataOfSnapshot(s chartSnapshot) *chart.ChartData {
	notes := append([]chart.MNote(nil), s.Notes...)
	if notes == nil {
		notes = []chart.MNote{}
	}
	chains := cloneGroups(s.Chains)
	if chains == nil {
		chains = [][]string{}
	}
	bpms := append([]chart.BpmEvent(nil), s.BPMEvents...)
	if bpms == nil {
		bpms = []chart.BpmEvent{}
	}
	links := append([]chart.Link(nil), s.Links...)
	if links == nil {
		links = []chart.Link{}
	}
	out := &chart.ChartData{
		Notes:     notes,
		Chains:    chains,
		BpmEvents: bpms,
		Meters:    append([]chart.MeterEvent(nil), s.Meters...),
		Links:     links,
		Version:   s.Version,
		FlyTime:   s.FlyTime,
	}
	if s.OffsetMS != chart.DefaultOffsetMS {
		v := s.OffsetMS
		out.OffsetMS = &v
	}
	return out
}

// chartFromRbChart 把解析出的 RBFF 谱面转成编辑器模型（对应 App.tsx loadPackage）。
func chartFromRbChart(c *rb.RbChart, seed int) *chart.ChartData {
	notes := rb.ChartToNotes(c, seed)
	bpms := make([]chart.BpmEvent, 0, len(c.Bpms))
	for _, b := range c.Bpms {
		bpms = append(bpms, chart.BpmEvent{Time: float64(b.Time), Bpm: b.Bpm})
	}
	out := &chart.ChartData{
		Notes:     notes,
		Chains:    rb.ChartChains(c),
		BpmEvents: chart.BpmEventsFromChart(c.Bpm, bpms),
		Links:     rb.ChartLinks(c),
		Version:   float64(c.Version),
		FlyTime:   chart.CommonFly(notes, 2400),
	}
	// 6 代（v20）谱面的时间直接对应音频时间：原版包没有 5 代客户端固定 1500ms 前导，
	// 默认 offset 必须为 0，否则悠久谱面音频会比谱面早约 1.5 秒。
	if c.Version == 20 {
		zero := 0.0
		out.OffsetMS = &zero
	}
	return out
}

// clearEditTransients 清理编辑中的瞬时状态（选择/拖拽/粘贴预览/菜单等）。
func (a *App) clearEditTransients() {
	a.menuOpen = -1
	a.menuHoverItm = -1
	a.prompt = nil
	a.modal = nil
	a.speedEdit = false
	a.speedDenOpen = false
	a.State.Selected = nil
	a.clip = nil
	a.hasPending = false
	a.pendingSrc = ""
	a.slideStart = nil
	a.hasSlidePos = false
	a.drag = nil
	a.hold = nil
	a.bpmDrag = nil
	a.speedDrag = nil
	a.hoverLinks = nil
	a.hoverTip = ""
	a.mouseInField = false
	a.seeking = false
	a.fieldScrub = nil
	a.volDrag = 0
	a.rpBlurAll()
	a.selBar = -1
	a.barDrag = nil
	a.meterFocus = 0
	a.diffDrag = nil
	a.offDrag = nil
	a.offClick = offsetClickInfo{}
}

func (a *App) resetHistory() {
	a.history = make(map[chart.Difficulty]*historyState)
	a.lastTouchKey = ""
}

// loadDifficultyFromStore 把 diffStore 里目标难度的谱面载入编辑区并把播放头归零。
func (a *App) loadDifficultyFromStore(d chart.Difficulty) {
	a.State.Difficulty = d
	if s, ok := a.diffStore[d]; ok {
		a.restore(s)
	} else {
		a.restore(snapshotOfChart(chart.EmptyChart(150)))
	}
	a.clearEditTransients()
	a.State.Now = 0
	a.engineSetNotes()
}

// setAllCharts 用三难度谱面替换 diffStore，清空撤销栈，载入当前难度。
func (a *App) setAllCharts(charts map[chart.Difficulty]*chart.ChartData) {
	store := make(map[chart.Difficulty]chartSnapshot, len(chart.DIFFS))
	for _, d := range chart.DIFFS {
		c := charts[d]
		if c == nil {
			c = chart.EmptyChart(150)
		}
		store[d] = snapshotOfChart(c)
	}
	a.diffStore = store
	a.resetHistory()
	a.loadDifficultyFromStore(a.State.Difficulty)
}

// collectCharts 收齐三难度数据（当前编辑区取实时状态，其它取存档）。
func (a *App) collectCharts() map[chart.Difficulty]*chart.ChartData {
	out := make(map[chart.Difficulty]*chart.ChartData, len(chart.DIFFS))
	for _, d := range chart.DIFFS {
		var snap chartSnapshot
		if d == a.State.Difficulty {
			snap = a.snapshot()
		} else if s, ok := a.diffStore[d]; ok {
			snap = s
		} else {
			snap = snapshotOfChart(chart.EmptyChart(150))
		}
		out[d] = chartDataOfSnapshot(snap)
	}
	return out
}

func cloneBytes(v []byte) []byte {
	if len(v) == 0 {
		return nil
	}
	return append([]byte(nil), v...)
}

func (a *App) setMeta(info rb.Info, cover []byte) {
	a.project.meta.Info = info.Clone()
	a.project.meta.Cover = cloneBytes(cover)
	a.State.SongTitle = rb.Str(a.project.meta.Info.Title)
	a.State.CoverData = a.project.meta.Cover
}

// normalizeKey 规范化 key 名："K1" / "K2" / ""（明文包）。
func normalizeKey(name string) string {
	switch name {
	case "K2", "K1", "":
		return name
	}
	return "K1"
}

// keyBytes 把 key 名映射成 16 字节 Blowfish key；明文包返回 nil（写入时不加密）。
func keyBytes(name string) []byte {
	switch name {
	case "K2":
		return rb.K2
	case "":
		return nil
	}
	return rb.K1
}

// pickBase 只保留随工程保存的原包条目（对应 pickBase）。
func pickBase(raw *rb.OrderedBytes) *rb.OrderedBytes {
	out := rb.NewOrderedBytes()
	if raw == nil {
		return out
	}
	for _, name := range rb.COPY_ONLY_ENTRIES {
		if v, ok := raw.Get(name); ok && v != nil {
			out.Set(name, v)
		}
	}
	return out
}

func (a *App) rawForExport() *rb.OrderedBytes {
	if a.project.raw != nil {
		return a.project.raw
	}
	if a.project.base != nil {
		return a.project.base
	}
	return rb.NewOrderedBytes()
}

// songName 生成默认文件名（对应 App.tsx songName）。
func (a *App) songName() string {
	id := "0"
	if a.project.meta.Info.ID != nil {
		id = strconv.FormatFloat(*a.project.meta.Info.ID, 'f', -1, 64)
	}
	title := rb.Str(a.project.meta.Info.Title)
	if title == "" {
		title = "未命名"
	}
	var b strings.Builder
	for _, r := range id + "_" + title {
		switch r {
		case '\\', '/', ':', '*', '?', '"', '<', '>', '|':
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ── 新建 / 导入 / 打开 ──────────────────────────────────────────────────

// clearAudioDisplay 取消后台音频任务并清掉波形/频谱/时长显示与引擎音频。
func (a *App) clearAudioDisplay() {
	a.audioEpoch++
	a.audioSlot.mu.Lock()
	a.audioSlot.epoch = a.audioEpoch
	a.audioSlot.has = false
	a.audioSlot.res = audioResult{}
	a.audioSlot.mu.Unlock()

	a.State.HasAudio = false
	a.State.Duration = 0
	a.State.AudioMS = 0
	a.State.Waveform = nil
	a.State.Spectrum = nil
	a.waveHi = nil
	a.resetWaveCache()
	if a.engine != nil {
		a.engine.SetAudio(nil)
	}
}

// resetProject 新建空工程（对应 resetProject；未保存确认由调用方处理）。
func (a *App) resetProject() {
	a.stopPlayback()
	a.clearAudioDisplay()
	lastDir := a.project.lastDir
	a.pendingAudio = nil
	a.project = projectState{audioName: "bgm.m4a", keyName: "K1", lastDir: lastDir}
	a.setMeta(rb.Info{}, nil)
	a.State.Meters = nil
	store := make(map[chart.Difficulty]chartSnapshot, len(chart.DIFFS))
	for _, d := range chart.DIFFS {
		store[d] = snapshotOfChart(chart.EmptyChart(150))
	}
	a.diffStore = store
	a.resetHistory()
	a.loadDifficultyFromStore(a.State.Difficulty)
	a.State.Dirty = false
	a.State.Selected = nil
	a.State.Now = 0
	a.engineSetNotes()
}

// importRBBytes 解析导入 .rb 包并替换当前工程（对应 onImportFile；错误返回给界面弹窗）。
func (a *App) importRBBytes(data []byte) error {
	p, err := rb.LoadRbPackage(data)
	if err != nil {
		return err
	}
	return a.applyRbPackage(p)
}

// applyRbPackage 把已在后台解析好的 .rb 包应用到主线程（v3.77 异步读取，避免卡顿）。
func (a *App) applyRbPackage(p *rb.RbPackage) error {
	a.stopPlayback()
	a.clearAudioDisplay()

	if p.Charts[chart.Basic] == nil && p.Charts[chart.Medium] == nil && p.Charts[chart.Hard] == nil && p.Charts[chart.Special] == nil {
		return errors.New("包里没有解析出谱面")
	}
	// 只有单一 SPECIAL 难度的包：若当前难度是空的，自动落到有谱面的难度上。
	if c := p.Charts[a.State.Difficulty]; c == nil || len(c.Notes) == 0 {
		for _, d := range []chart.Difficulty{chart.Hard, chart.Special, chart.Medium, chart.Basic} {
			if c := p.Charts[d]; c != nil && len(c.Notes) > 0 {
				a.State.Difficulty = d
				break
			}
		}
	}

	a.project.raw = p.Raw
	a.project.base = pickBase(p.Raw)
	a.project.keyName = normalizeKey(p.KeyName)
	a.project.audioBytes = cloneBytes(p.Bgm)
	a.project.audioPath = ""
	a.project.projPath = ""
	a.pendingAudio = nil
	if a.project.audioName == "" {
		a.project.audioName = "bgm.m4a"
	}
	a.setMeta(p.Info, p.Cover)

	charts := make(map[chart.Difficulty]*chart.ChartData, len(chart.DIFFS))
	for _, d := range chart.DIFFS {
		c := p.Charts[d]
		if c == nil {
			charts[d] = chart.EmptyChart(150)
			continue
		}
		charts[d] = chartFromRbChart(c, a.State.RandSeed)
	}
	a.setAllCharts(charts)
	a.State.Dirty = false
	a.State.Now = 0

	if len(a.project.audioBytes) > 0 {
		a.startAudioLoad(a.project.audioBytes, false)
	}
	return nil
}

// importPlyBytes v3.64：载入裸 RBFF 谱面（悠久 .ply，无歌曲包/无音源/无封面）。
// diff 为 0..3 的目标难度（Basic/Medium/Hard/Special），-1 时默认放到 Hard。
func (a *App) importPlyBytes(data []byte, title string, diff int) error {
	parsed, err := rb.ParseRbff(data)
	if err != nil {
		return err
	}
	return a.applyParsedPly(parsed, title, diff)
}

// applyParsedPly 把已在后台解析好的 .ply（RBFF）谱面应用到主线程（v3.77 异步读取）。
func (a *App) applyParsedPly(parsed *rb.RbChart, title string, diff int) error {
	if diff < 0 || diff > 3 {
		diff = 2
	}
	a.stopPlayback()
	a.clearAudioDisplay()

	a.project.raw = nil
	a.project.projPath = ""
	a.project.base = rb.NewOrderedBytes()
	a.project.keyName = "K1"
	a.project.audioBytes = nil
	a.project.audioPath = ""
	a.pendingAudio = nil
	if title == "" {
		title = "未命名乐曲"
	}
	artist := "unknown artist"
	a.setMeta(rb.Info{Title: &title, Artist: &artist}, nil)

	charts := make(map[chart.Difficulty]*chart.ChartData, len(chart.DIFFS))
	for _, d := range chart.DIFFS {
		charts[d] = chart.EmptyChart(150)
	}
	charts[selectDiffs[diff]] = chartFromRbChart(parsed, a.State.RandSeed)
	a.State.Difficulty = selectDiffs[diff]
	a.setAllCharts(charts)
	a.State.Dirty = false
	a.State.Selected = nil
	a.State.Now = 0
	return nil
}

// OpenPath 打开命令行传入的 .rb / .rbproj / .ply（按扩展名分派；供“用本程序打开”与自动化验收使用）。
func (a *App) OpenPath(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".rbproj":
		err = a.openProjectBytes(data)
	case ".ply":
		err = a.importPlyBytes(data, titleFromFile(path), -1)
	default:
		err = a.importRBBytes(data)
	}
	if err == nil {
		a.project.lastDir = filepath.Dir(path)
		a.project.lastRuby = path
		if strings.EqualFold(filepath.Ext(path), ".rbproj") {
			a.project.projPath = path
		}
	}
	return err
}

// ShowToast 供宿主展示启动错误等提示。
func (a *App) ShowToast(text string, isErr bool) { a.showToast(text, isErr) }

// openProjectBytes 读取 .rbproj 工程并替换当前工程（对应 openProjectFile）。
func (a *App) openProjectBytes(data []byte) error {
	proj, err := rb.LoadProjectFile(data)
	if err != nil {
		return err
	}
	a.stopPlayback()
	a.clearAudioDisplay()

	a.project.raw = nil
	a.project.projPath = ""
	a.project.meta.Info = proj.Meta.Info.Clone()
	a.project.meta.Cover = cloneBytes(proj.Meta.Cover)
	a.project.audioBytes = cloneBytes(proj.Audio)
	a.project.audioPath = ""
	a.pendingAudio = nil
	if proj.AudioName != nil {
		a.project.audioName = *proj.AudioName
	} else {
		a.project.audioName = "bgm.m4a"
	}
	a.project.base = proj.Base
	if a.project.base == nil {
		a.project.base = rb.NewOrderedBytes()
	}
	a.project.keyName = normalizeKey(proj.KeyName)
	a.State.SongTitle = rb.Str(a.project.meta.Info.Title)
	a.State.CoverData = a.project.meta.Cover

	a.setAllCharts(proj.Charts)
	a.State.Dirty = false
	a.State.Selected = nil
	a.State.Now = 0

	if len(a.project.audioBytes) > 0 {
		a.startAudioLoad(a.project.audioBytes, false)
	}
	return nil
}

// ── 保存 / 导出 ─────────────────────────────────────────────────────────

// buildProjectBytes 生成 .rbproj 字节（对应 saveProjectNow；BPM 范围始终由谱面推导）。
func (a *App) buildProjectBytes() ([]byte, error) {
	charts := a.collectCharts()
	br := chart.BpmRangeFromCharts(charts)
	meta := rb.ProjectMeta{Info: a.project.meta.Info.Clone(), Cover: a.project.meta.Cover}
	bpmMin, bpmMax := br.Min, br.Max
	meta.Info.BpmMin = &bpmMin
	meta.Info.BpmMax = &bpmMax
	name := a.project.audioName
	if name == "" {
		name = "bgm.m4a"
	}
	key := normalizeKey(a.project.keyName)
	return rb.SaveProjectFile(meta, charts, a.project.audioBytes, &name, a.project.base, key)
}

// exportIssues 计算导出的错误/警告清单（对应 exportIssues）。
func (a *App) exportIssues() []rb.Issue {
	charts := a.collectCharts()
	raw := a.rawForExport()
	var issues []rb.Issue
	for _, d := range chart.DIFFS {
		c := charts[d]
		entry := rb.CHART_ENTRY[d]
		_, rawHas := raw.Get(entry)
		if (c == nil || len(c.Notes) == 0) && !rawHas {
			continue
		}
		for _, i := range rb.ValidateChart(c) {
			issues = append(issues, rb.Issue{Level: i.Level, Text: string(d) + "：" + i.Text})
		}
	}
	have := map[string]bool{}
	for _, k := range raw.Keys {
		have[k] = true
	}
	if a.project.base != nil {
		for _, k := range a.project.base.Keys {
			have[k] = true
		}
	}
	if len(have) == 0 && len(a.project.audioBytes) > 0 {
		issues = append(issues, rb.Issue{Level: "warn", Text: "没有原始包条目：将缺少 pre / title_* / artist_*，客户端可能不显示曲名与预览"})
	} else if len(have) > 0 {
		for _, name := range rb.COPY_ONLY_ENTRIES {
			if !have[name] {
				issues = append(issues, rb.Issue{Level: "warn", Text: "缺少原始条目 " + name})
			}
		}
	}
	// 导出会把工程音频写成 bgm 时，按文档（reflect-beat-plus-rb-format §8.4）检查是否游戏可解码
	if _, hasBgm := raw.Get("bgm"); !hasBgm && len(a.project.audioBytes) > 0 {
		if problem := audio.GameAudioIssue(a.project.audioBytes); problem != "" {
			issues = append(issues, rb.Issue{Level: "warn", Text: "bgm 不符合游戏音频要求：" + problem})
		}
	}
	return issues
}

// buildExportBytes 生成 .rb 谱面字节（对应 exportPackage）。
func (a *App) buildExportBytes() ([]byte, error) {
	return rb.ExportPackage(rb.ExportOptions{
		Raw:        a.rawForExport(),
		Audio:      a.project.audioBytes,
		Meta:       rb.ProjectMeta{Info: a.project.meta.Info.Clone(), Cover: a.project.meta.Cover},
		Charts:     a.collectCharts(),
		Key:        keyBytes(normalizeKey(a.project.keyName)),
		DurationMs: a.exportBaseDurationMs(),
	})
}

// ── 原生对话框流程 ──────────────────────────────────────────────────────

func msgBox(owner uintptr, text string, flags uint32) int {
	return win32.MessageBox(owner, text, appTitle, flags|win32.MB_SETFOREGROUND)
}

// confirmDiscard 有未保存修改时询问是否继续（对应 confirmDiscard）。
func (a *App) confirmDiscard() bool {
	if !a.State.Dirty {
		return true
	}
	return msgBox(a.hwnd, "当前工程有未保存的修改，继续会丢失。确定继续？",
		win32.MB_OKCANCEL|win32.MB_ICONWARNING) == win32.IDOK
}

// ConfirmClose 窗口关闭前确认（未保存时弹原生确认框，对应旧桌面外壳）。
func (a *App) ConfirmClose() bool {
	a.saveSettingsIfEnabled()
	if !a.State.Dirty {
		return true
	}
	return msgBox(a.hwnd, "当前工程有未保存的修改，确定要退出吗？",
		win32.MB_OKCANCEL|win32.MB_ICONWARNING) == win32.IDOK
}

func (a *App) cmdNew() {
	if !a.confirmDiscard() {
		return
	}
	a.resetProject()
}

func (a *App) cmdImport() {
	if !a.confirmDiscard() {
		return
	}
	p, ok := win32.OpenFileDialog(a.hwnd, "导入 .rb 谱面", [][2]string{
		{"RB 谱面 (*.rb;*.ply)", "*.rb;*.ply"},
		{"所有文件 (*.*)", "*.*"},
	}, a.project.lastDir)
	if !ok {
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		msgBox(a.hwnd, "导入失败："+err.Error(), win32.MB_OK|win32.MB_ICONERROR)
		return
	}
	if err := a.importRBBytes(data); err != nil {
		msgBox(a.hwnd, "导入失败："+err.Error(), win32.MB_OK|win32.MB_ICONERROR)
		return
	}
	a.project.lastDir = filepath.Dir(p)
}

func (a *App) cmdOpenProject() {
	if !a.confirmDiscard() {
		return
	}
	p, ok := win32.OpenFileDialog(a.hwnd, "打开工程", [][2]string{
		{"RB 工程 (*.rbproj)", "*.rbproj"},
		{"所有文件 (*.*)", "*.*"},
	}, a.project.lastDir)
	if !ok {
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		msgBox(a.hwnd, "打开工程失败："+err.Error(), win32.MB_OK|win32.MB_ICONERROR)
		return
	}
	if err := a.openProjectBytes(data); err != nil {
		msgBox(a.hwnd, "打开工程失败："+err.Error(), win32.MB_OK|win32.MB_ICONERROR)
		return
	}
	a.project.lastDir = filepath.Dir(p)
	a.project.projPath = p
}

// writeFileAtomic 先写临时文件再改名覆盖（与旧版桌面外壳一致）。
func writeFileAtomic(dst string, data []byte) error {
	tmp := dst + ".rbsave.tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("写入文件失败：%w", err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存文件失败：%w", err)
	}
	return nil
}

// cmdSaveProject 保存工程：已加载/保存过的 .rbproj 直接写回原路径（Ctrl+S 不弹窗）；
// 只有新建或刚导入 .rb、尚无工程路径时才弹出保存文件对话框。
func (a *App) cmdSaveProject() {
	if path := a.project.projPath; path != "" {
		bytes, err := a.buildProjectBytes()
		if err != nil {
			msgBox(a.hwnd, "保存失败："+err.Error(), win32.MB_OK|win32.MB_ICONERROR)
			return
		}
		if err := writeFileAtomic(path, bytes); err != nil {
			msgBox(a.hwnd, "保存失败："+err.Error(), win32.MB_OK|win32.MB_ICONERROR)
			return
		}
		a.project.lastDir = filepath.Dir(path)
		a.project.lastRuby = path
		a.State.Dirty = false
		a.showToast("已保存到 "+path, false)
		return
	}
	bytes, err := a.buildProjectBytes()
	if err != nil {
		msgBox(a.hwnd, "保存失败："+err.Error(), win32.MB_OK|win32.MB_ICONERROR)
		return
	}
	path, ok := win32.SaveFileDialog(a.hwnd, "保存工程", [][2]string{
		{"RB 工程 (*.rbproj)", "*.rbproj"},
	}, a.songName()+".rbproj", "rbproj", a.project.lastDir)
	if !ok {
		return
	}
	if err := writeFileAtomic(path, bytes); err != nil {
		msgBox(a.hwnd, "保存失败："+err.Error(), win32.MB_OK|win32.MB_ICONERROR)
		return
	}
	a.project.lastDir = filepath.Dir(path)
	a.project.lastRuby = path
	a.project.projPath = path
	a.State.Dirty = false
	a.showToast("已保存到 "+path, false)
}

func (a *App) cmdExportRB() {
	a.openExportDialog()
}

// ── 异步音频解码 + 波形/频谱 ────────────────────────────────────────────

// startAudioLoad 后台解码音频并生成波形/频谱；连续导入时旧结果按 epoch 丢弃。
// upgradeGame=true 且音频不是游戏客户端要求的格式（M4A AAC-LC 44.1kHz 立体声 mp42）时，
// 额外转码一份游戏兼容 M4A（res.gameAudio），用于外部载入的音频写进工程/导出 .rb。
func (a *App) startAudioLoad(data []byte, upgradeGame bool) {
	ep := a.audioEpoch
	a.audioSlot.mu.Lock()
	a.audioSlot.epoch = ep
	a.audioSlot.has = false
	a.audioSlot.res = audioResult{}
	a.audioSlot.mu.Unlock()
	if len(data) == 0 {
		return
	}
	go func() {
		loaded, err := audio.PrepareAudio(data)
		var game []byte
		if upgradeGame && err == nil && loaded != nil && audio.GameAudioIssue(data) != "" {
			// 非游戏格式（Ogg/WAV/非 mp42 或带 edts 的 M4A）：纯 Go 转成游戏要求的 M4A，
			// 编辑器仍可正常播放；工程里保存转码结果，导出 .rb 才能被客户端播放。
			if enc, eerr := audio.EncodeGameM4A(loaded.Decoded); eerr == nil && audio.GameAudioIssue(enc) == "" {
				game = enc
			}
		}
		a.audioSlot.mu.Lock()
		if a.audioSlot.epoch == ep {
			a.audioSlot.res = audioResult{loaded: loaded, err: err, gameAudio: game}
			a.audioSlot.has = true
		}
		a.audioSlot.mu.Unlock()
	}()
}

func convertWaveform(wf *audio.Waveform) *Waveform {
	if wf == nil || len(wf.Data) == 0 {
		return nil
	}
	data := make([]float64, len(wf.Data))
	for i, v := range wf.Data {
		data[i] = float64(v)
	}
	return &Waveform{Duration: wf.Duration, Data: data}
}

func convertSpectrum(sp *audio.BandAnalysis, durationSec float64) *BandAnalysis {
	if sp == nil {
		return nil
	}
	color := make([]int, len(sp.Color))
	for i, v := range sp.Color {
		color[i] = int(v)
	}
	return &BandAnalysis{Duration: durationSec, Frames: sp.Frames, HopSeconds: sp.HopSeconds, Color: color}
}

func (a *App) applyLoadedAudio(loaded *audio.LoadedAudio) {
	if loaded == nil || loaded.Decoded == nil {
		a.State.HasAudio = false
		a.State.Duration = 0
		a.State.AudioMS = 0
		a.State.Waveform = nil
		a.State.Spectrum = nil
		a.waveHi = nil
		a.resetWaveCache()
		if a.engine != nil {
			a.engine.SetAudio(nil)
		}
		return
	}
	a.State.HasAudio = true
	a.State.AudioMS = loaded.DurationMS + audio.ClientLeadMS
	a.refreshDuration()
	a.State.Waveform = convertWaveform(loaded.Waveform)
	a.resetWaveCache()
	a.waveHi = newWaveformHi(loaded.Display)
	durSec := loaded.DurationMS / 1000
	if loaded.Waveform != nil && loaded.Waveform.Duration > 0 {
		durSec = loaded.Waveform.Duration
	}
	a.State.Spectrum = convertSpectrum(loaded.Spectrum, durSec)
	if a.engine != nil {
		a.engine.SetAudio(loaded)
		a.engine.SetNotes(a.currentNotes())
	}
}

func (a *App) consumeAudioResult() bool {
	a.audioSlot.mu.Lock()
	if !a.audioSlot.has {
		a.audioSlot.mu.Unlock()
		return false
	}
	ep := a.audioSlot.epoch
	res := a.audioSlot.res
	a.audioSlot.has = false
	a.audioSlot.res = audioResult{}
	a.audioSlot.mu.Unlock()

	if ep != a.audioEpoch {
		return false
	}
	a.audioLoadedEpoch = ep
	if res.err != nil {
		a.pendingAudio = nil
		if a.rpInputs != nil && a.rpFocus != rpAudioIdx {
			a.rpInputs[rpAudioIdx].SetText(a.project.audioPath)
		}
		a.showToast("音频加载失败："+res.err.Error(), true)
		return true
	}
	if pa := a.pendingAudio; pa != nil {
		// 从路径/拖拽载入的新音频：解码成功后才替换工程音频，失败时保留原音频不动
		a.pendingAudio = nil
		a.stopPlayback()
		if res.gameAudio != nil {
			a.project.audioBytes = res.gameAudio
			a.project.audioName = gameAudioName(pa.name)
		} else {
			a.project.audioBytes = pa.data
			a.project.audioName = pa.name
		}
		a.rpSetAudioPath(pa.path)
		a.State.Dirty = true
		msg := "已载入音频：" + pa.name
		if res.gameAudio != nil {
			msg += "（已转为游戏 M4A）"
		}
		a.showToast(msg, false)
	} else if res.gameAudio != nil {
		// 打开工程时音频不是游戏格式：同样升级为游戏兼容 M4A，导出才可用
		a.project.audioBytes = res.gameAudio
		a.project.audioName = gameAudioName(a.project.audioName)
	}
	a.applyLoadedAudio(res.loaded)
	return true
}

// gameAudioName 把音频文件名扩展名换成转码后的 .m4a。
func gameAudioName(name string) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if base == "" {
		return "bgm.m4a"
	}
	return base + ".m4a"
}

// Tick 由主窗口 16ms 定时器驱动：推进播放时钟、收取异步音频结果、维护提示框与设置写盘。
// 返回 true 表示需要重绘。
func (a *App) Tick() bool {
	dirty := a.tickScreenFade()
	// 演奏精灵空闲预烘焙：选曲/编辑器空闲帧以及演奏开场阶段继续按预算分批处理（完成后自动停止）。
	if a.r != nil {
		a.demoPrebakeStep(2 * time.Millisecond)
	}
	// 游戏演示模式：由 demoTick 接管（推进谱面时间、自动命中结算、特效动画）
	if a.demo != nil && a.demo.active {
		if a.demoTick() {
			dirty = true
		}
		a.saveSettingsIfEnabled()
		return dirty
	}
	// 选曲/编辑器空闲帧：分批预热资产位图到 GPU，摊平演奏中首次出现大块新贴图（如首次 JustReflec）时的卡顿。
	if a.r != nil {
		a.r.WarmStep(2 * time.Millisecond)
	}
	// v3.64：选曲画面（后台扫描歌曲目录 + 封面展开/滚动/过渡动画）
	if a.selectUI != nil && a.selectUI.active {
		if a.selectTick() {
			dirty = true
		}
		a.saveSettingsIfEnabled()
		return dirty
	}
	if a.modal != nil || a.speedEdit || a.rpFocus >= 0 || a.meterFocus != 0 {
		// 输入光标闪烁需要持续重绘
		dirty = true
	}
	if a.engine != nil {
		now := a.engine.NowMS()
		st := a.engine.State()
		if st.Playing != a.State.Playing || math.Abs(now-a.State.Now) > 0.001 {
			a.State.Playing = st.Playing
			// 允许负谱面时间（offset 前的音频预卷）：不能把引擎时钟夹回 0，否则停在预卷/offset 前的位置
			// 会被 UI 强行拉回起始线，再点播放也不是「停在哪从哪开始」。
			a.State.Now = now
			dirty = true
		}
		if st.Playing {
			dirty = true
		}
	}
	audioRes := a.consumeAudioResult()
	if audioRes {
		dirty = true
	}
	if a.toastText != "" && !time.Now().Before(a.toastUntil) {
		a.toastText = ""
		dirty = true
	}
	a.saveSettingsIfEnabled()
	return dirty
}

// ── 提示条（对应旧版桌面外壳右下角 toast）──────────────────────────────

func (a *App) showToast(text string, isErr bool) {
	if text == "" {
		return
	}
	a.toastText = text
	a.toastErr = isErr
	d := 3600 * time.Millisecond
	if isErr {
		d = 8000 * time.Millisecond
	}
	a.toastUntil = time.Now().Add(d)
}

func wrapToastLines(c *canvas, text string, st render.TextStyle, maxW float32) []string {
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		if para == "" {
			lines = append(lines, "")
			continue
		}
		var cur []rune
		for _, r := range para {
			cand := string(append(append([]rune(nil), cur...), r))
			if len(cur) > 0 && c.measure(cand, st) > maxW {
				lines = append(lines, string(cur))
				cur = []rune{r}
			} else {
				cur = append(cur, r)
			}
		}
		lines = append(lines, string(cur))
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}

func (a *App) drawToast(c *canvas) {
	text := a.toastText
	if text == "" {
		return
	}
	st := c.textStyle(13, 400, render.Hex(0xe9f0fa))
	st.NoClip = true
	const maxW float32 = 560
	padX, padY := float32(14), float32(10)
	lines := wrapToastLines(c, text, st, maxW-2*padX)
	lineH := c.lhText("已保存到 Ag", 13, 400)
	if lineH < 18 {
		lineH = 20
	}
	w := float32(0)
	for _, ln := range lines {
		if lw := c.measure(ln, st); lw > w {
			w = lw
		}
	}
	boxW := w + 2*padX
	if boxW > maxW {
		boxW = maxW
	}
	if boxW < 40 {
		boxW = 40
	}
	boxH := float32(len(lines))*lineH + 2*padY
	x := c.w - 18 - boxW
	// 上移 demoFabLift，避开右下角「游戏演示」悬浮按钮
	y := c.h - 18 - boxH - demoFabLift

	// box-shadow: 0 10px 30px rgba(0,0,0,.5)
	for i := 5; i >= 1; i-- {
		e := float32(i) * 3
		dy := float32(i)*2 + 2
		c.roundBox(x-e, y+dy, boxW+2*e, boxH+2*e, 8+e, render.Color{R: 0, G: 0, B: 0, A: 0.1})
	}
	bg := render.Hex(0x101826)
	border := render.Hex(0x2a3a52)
	if a.toastErr {
		bg = render.Hex(0x3a1418)
		border = render.Hex(0x7a2a33)
	}
	c.roundBoxBorder(x, y, boxW, boxH, 8, bg, border, c.bw)
	for i, ln := range lines {
		c.textLeft(ln, x+padX, y+padY+float32(i)*lineH, lineH, st)
	}
}

// ── 设置持久化（替代 localStorage：%AppData%\RBEditor\settings.json）────

type settingsData struct {
	Zoom       float64 `json:"zoom"`
	ShowRandom bool    `json:"showRandom"`
	SplitTop   bool    `json:"splitTop"`
	MusicVol   int     `json:"musicVol"`
	HitVol     int     `json:"hitVol"`
	Delay      int     `json:"delay"`
	// v3.66：默认进入选曲模式时恢复上次歌曲目录与是否包含子目录
	SelectRoot      string `json:"selectRoot,omitempty"`
	SelectRecursive bool   `json:"selectRecursive"`
}

func defaultSettings() settingsData {
	return settingsData{Zoom: 1, ShowRandom: true, SplitTop: false, MusicVol: 100, HitVol: 100, Delay: 70, SelectRecursive: true}
}

// currentSettings 汇总编辑器设置与选曲记忆字段（用于写盘与变更比较）。
func (a *App) currentSettings() settingsData {
	sd := settingsFromState(a.State)
	sd.SelectRoot = a.selectRootSaved
	sd.SelectRecursive = a.selectRecursiveSaved
	return sd
}

func clampF(v, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func roundDelay(v float64) int {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return int(math.Round(v))
}

func settingsFromState(s State) settingsData {
	return settingsData{
		Zoom:       clampF(s.Zoom, 0.25, 4),
		ShowRandom: s.ShowRandom,
		SplitTop:   s.SplitTop,
		MusicVol:   int(math.Round(clampF(s.MusicVol*100, 0, 100))),
		HitVol:     int(math.Round(clampF(s.HitVol*100, 0, 100))),
		Delay:      roundDelay(s.Delay),
	}
}

func (a *App) applySettings(sd settingsData) {
	a.State.Zoom = clampF(sd.Zoom, 0.25, 4)
	chart.SetZoom(a.State.Zoom)
	a.State.ShowRandom = sd.ShowRandom
	a.State.SplitTop = sd.SplitTop
	a.State.MusicVol = clampF(float64(sd.MusicVol), 0, 100) / 100
	a.State.HitVol = clampF(float64(sd.HitVol), 0, 100) / 100
	a.State.Delay = float64(sd.Delay)
	a.selectRootSaved = strings.TrimSpace(sd.SelectRoot)
	a.selectRecursiveSaved = sd.SelectRecursive
	a.pushSettingsToEngine()
}

func settingsPathDefault() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "RBEditor", "settings.json")
}

// LoadSettings 启动时恢复上次设置（缺字段/损坏文件回落到默认值）。
func (a *App) LoadSettings() {
	a.settingsPath = settingsPathDefault()
	a.loadSettingsFrom(a.settingsPath)
	a.settingsOn = true
}

func (a *App) loadSettingsFrom(path string) {
	sd := defaultSettings()
	if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
		_ = json.Unmarshal(b, &sd)
	}
	a.applySettings(sd)
	a.lastSettings = settingsJSON(a.currentSettings())
}

func settingsJSON(sd settingsData) string {
	b, _ := json.Marshal(sd)
	return string(b)
}

func (a *App) saveSettingsIfEnabled() {
	if !a.settingsOn || a.settingsPath == "" {
		return
	}
	cur := settingsJSON(a.currentSettings())
	if cur == a.lastSettings {
		return
	}
	if dir := filepath.Dir(a.settingsPath); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	if err := os.WriteFile(a.settingsPath, []byte(cur), 0o644); err == nil {
		a.lastSettings = cur
	}
}
