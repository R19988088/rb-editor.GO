package ui

import (
	"math"
	"strings"
	"sync"
	"time"

	"rbeditor/internal/assets"
	"rbeditor/internal/audio"
	"rbeditor/internal/chart"
)

// ── 游戏模式声效（v3.24）────────────────────────────────────────────────────
//
// 资源来源：官方 ReflecBeat DX 2.1.0 安装包 Sounds/（内嵌到 internal/assets/se/*.m4a，原样拷贝）：
//   - SHOT：SD_SHOT_DEFAULT1_{JUST,GREAT,GOOD,RIVAL}.m4a —— 命中打击音；
//     RIVAL 用于 2P CPU 对手命中（其它玩家/对手命中音），玩家 JUST/GREAT/GOOD 用对应判定音；
//   - Classic SE：SD_SE_SPECIAL（JustReflec 发射）、CLEAR / GRA / NEW（结算）、
//     RESULT_WINDOW / RESULT_SCORE（结算窗口/滚分）、SELECT01 / TAB / WINDOW_OPEN / WINDOW_CLOSE（UI 按钮/暂停）。
//
// 解码与重采样在后台 goroutine 做一次（M4A → 单声道 → 设备采样率），避免首次命中卡主线程；
// 音效经 audio.Engine.PlayEffect 走独立音效队列（不受 hitSound 开关/打击音音量影响）。
// 没有可用输出设备（DeviceErr!=nil）时整个声效库静默禁用，不影响无音频单测。

var demoSENames = []string{
	"shot_just", "shot_great", "shot_good", "shot_rival",
	"se_special", "se_clear", "se_gra", "se_new",
	"se_select", "se_tab", "se_window_open", "se_window_close",
	"se_result_window", "se_result_score",
}

// r6SENames：悠久（6 代）原版 assets/audio/se 的 36 个官方 OGG 音效（内嵌 r6/se/<name>.ogg），
// 解码器原生支持 Vorbis，无需转码。键名前缀 "r6:"。
var r6SENames = []string{
	"sys_button_next", "sys_common_cancel", "sys_common_credit", "sys_common_cursor",
	"sys_common_konami_logo", "sys_common_ok", "sys_decide_mode", "sys_decide_music",
	"sys_favoritebutton", "sys_gameover", "sys_music_new_open", "sys_scrollbar_moves",
	"sys_select_difficulty", "sys_select_music", "sys_shot_damage",
	"sys_shot_default1_bigbang", "sys_shot_default1_bigbang_rival", "sys_shot_default1_good",
	"sys_shot_default1_great", "sys_shot_default1_just", "sys_shot_default1_long_end",
	"sys_shot_default1_long_loop", "sys_shot_default1_long_on", "sys_shot_default1_rival",
	"sys_sort_change", "sys_sort_decide", "sys_sortaction", "sys_stage_clear", "sys_stage_failed",
	"sys_tab_change", "sys_vox_fullcombo", "sys_vox_gameready1", "sys_vox_musicselect",
	"sys_vox_titlecall", "sys_window_close", "sys_window_open",
}

// v3.25：Classic 主题官方语音（IPA Sounds/01_Classic/VOICE 与 素材/RBDX_2.1.0/Audio/01_Classic/VOICE 同名同大小）。
var demoVoiceNames = []string{
	"SD_CV_BASIC", "SD_CV_BATTLESTART", "SD_CV_BLUEWIN", "SD_CV_DECIDE", "SD_CV_DRAW",
	"SD_CV_EXCELLENT", "SD_CV_FULLCOMBO", "SD_CV_HARD", "SD_CV_MEDIUM", "SD_CV_MUSICSELECT",
	"SD_CV_NEW", "SD_CV_NEWRECORD", "SD_CV_REDWIN", "SD_CV_REFLECBEAT", "SD_CV_RESULT",
	"SD_CV_THANKYOU", "SD_CV_YOULOSE", "SD_CV_YOUWIN",
}

// v3.35：ReflecBeatNext v1.2.3 APK rbplus_shots.rbskin 的 33 套官方打击音（点击音）素材表。
// 内嵌路径 se/shots/<set>_<judge>.m4a（judge: just/great/good/rival）。
var demoShotSetNames = []string{
	"96", "BASEBALL", "BOMB", "CLAP", "DEFAULT1", "DEFAULT2", "DEFAULT3",
	"ELECTRO1", "ELECTRO2", "ELECTRO3", "ELECTRO4", "ELECTRO5", "ELECTRO6",
	"FIGHT", "FIREWORKS", "HIT", "HOCKEY", "JAPAN", "JAPAN2", "JINGLEBELL",
	"LATIN", "LIGHT", "PAWAPURO", "PERCUSSION", "PERCUSSION2", "QRISPY", "SOTA",
	"STEEL", "SWORD", "TABLETENNIS", "TAMBOURINE", "TENNIS", "VOLLEYBALL",
}

// demoShotAsset 返回某套打击音某判定的内嵌素材路径（set 不区分大小写；未知套回退 DEFAULT1）。
func demoShotAsset(set string, judge int) string {
	j := []string{"just", "great", "good", "rival"}
	if judge < 0 || judge > 3 {
		judge = 0
	}
	up := strings.ToUpper(strings.TrimSpace(set))
	out := ""
	for _, n := range demoShotSetNames {
		if n == up {
			out = n
			break
		}
	}
	if out == "" {
		out = "DEFAULT1"
	}
	return "se/shots/" + strings.ToLower(out) + "_" + j[judge] + ".m4a"
}

type demoSEPending struct {
	name    string
	gain    float64
	dueNano int64
}

type demoSEBank struct {
	eng      *audio.Engine
	mu       sync.Mutex
	bufs     map[string][]float32
	pending  []demoSEPending
	ready    bool
	loadDone bool
	devRate  int
	// 选曲/GMVS 循环 BGM（r6/bgm/*.ogg）：loopKey 非空表示希望循环播放。
	loopKey     string
	loopGain    float64
	loopApplied string
}

// 6 代原版 BGM（RB_悠久/assets/audio/bgm/ 原样内嵌到 r6/bgm/）。
const (
	r6BGMAsset      = "r6/bgm/sys_bgm_music_select.ogg" // 选曲 MUSIC SELECT 循环
	r6BGMReadyAsset = "r6/bgm/sys_bgm_ready.ogg"        // v3.71：GMVS 准备画面循环
)

// 循环 BGM 在 demoSEBank.bufs 里的键名（与 loadAll 对应）。
const (
	r6BGMBufSelect = "r6:bgm:select"
	r6BGMBufReady  = "r6:bgm:ready"
)

func newDemoSEBank(eng *audio.Engine) *demoSEBank {
	b := &demoSEBank{eng: eng, bufs: make(map[string][]float32)}
	if eng == nil {
		return b
	}
	st := eng.State()
	if st.DeviceErr != nil || st.DeviceRate <= 0 {
		return b
	}
	b.ready = true
	b.devRate = st.DeviceRate
	go b.loadAll(st.DeviceRate)
	return b
}

// loadAll 在后台解码全部内嵌 SE（含 Classic VOICE）并线性重采样到输出设备采样率。
func (b *demoSEBank) loadAll(devRate int) {
	load := func(key, path string) {
		data, err := assets.Read(path)
		if err != nil {
			return
		}
		dec, err := audio.DecodeAudio(data)
		if err != nil || dec == nil || dec.Frames == 0 || len(dec.Channels) == 0 {
			return
		}
		mono := make([]float32, dec.Frames)
		if len(dec.Channels) > 1 {
			for i := 0; i < dec.Frames; i++ {
				mono[i] = 0.5 * (dec.Channels[0][i] + dec.Channels[1][i])
			}
		} else {
			copy(mono, dec.Channels[0])
		}
		out := demoResampleMono(mono, dec.SampleRate, devRate)
		b.mu.Lock()
		b.bufs[key] = out
		b.mu.Unlock()
	}
	for _, name := range demoSENames {
		load(name, "se/"+name+".m4a")
	}
	for _, name := range demoVoiceNames {
		load("voice:"+name, "voice/"+name+".m4a")
	}
	for _, name := range r6SENames {
		load("r6:"+name, "r6/se/"+name+".ogg")
	}
	load(r6BGMBufSelect, r6BGMAsset)
	load(r6BGMBufReady, r6BGMReadyAsset)
	b.mu.Lock()
	b.loadDone = true
	b.mu.Unlock()
}

func demoResampleMono(src []float32, srcRate, dstRate int) []float32 {
	if len(src) == 0 || srcRate <= 0 || dstRate <= 0 {
		return nil
	}
	if srcRate == dstRate {
		out := make([]float32, len(src))
		copy(out, src)
		return out
	}
	n := int(math.Ceil(float64(len(src)) * float64(dstRate) / float64(srcRate)))
	if n < 1 {
		n = 1
	}
	out := make([]float32, n)
	step := float64(srcRate) / float64(dstRate)
	for i := 0; i < n; i++ {
		pos := float64(i) * step
		j := int(pos)
		if j >= len(src) {
			break
		}
		frac := float32(pos - float64(j))
		a := src[j]
		if j+1 < len(src) {
			out[i] = a + (src[j+1]-a)*frac
		} else {
			out[i] = a
		}
	}
	return out
}

// Loaded 返回已解码出的音效数量（测试/诊断用）。
func (b *demoSEBank) Loaded() int {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.bufs)
}

// Play 立即播放一个音效（尚未解码完成或设备不可用时静默忽略）。
func (b *demoSEBank) Play(name string, gain float64) {
	if b == nil || !b.ready {
		return
	}
	b.mu.Lock()
	s := b.bufs[name]
	if len(s) == 0 && !b.loadDone {
		// 首次加载尚未完成：先排队，等解码完成后的 Tick 补播，避免第一次进选曲丢音。
		b.pending = append(b.pending, demoSEPending{name: name, gain: gain, dueNano: time.Now().UnixNano()})
		b.mu.Unlock()
		return
	}
	b.mu.Unlock()
	if len(s) > 0 && b.eng != nil {
		b.eng.PlayEffect(s, gain)
	}
}

// PlayAfter 延迟播放一个音效（结算窗口/滚分等需要跟 UI 动画对齐的短音序）。
func (b *demoSEBank) PlayAfter(name string, delay time.Duration, gain float64) {
	if b == nil || !b.ready {
		return
	}
	b.mu.Lock()
	b.pending = append(b.pending, demoSEPending{
		name: name, gain: gain, dueNano: time.Now().Add(delay).UnixNano(),
	})
	b.mu.Unlock()
}

// StartLoop 请求循环播放一条已内嵌 PCM（key 形如 "r6:bgm:select"）。未解码完成时由 Tick 补起播。
func (b *demoSEBank) StartLoop(key string, gain float64) {
	if b == nil || !b.ready || key == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.loopKey = key
	b.loopGain = gain
	if s := b.bufs[key]; len(s) > 0 && b.eng != nil && b.loopApplied != key {
		b.eng.PlayAuxLoop(s, gain)
		b.loopApplied = key
	}
}

// StopLoop 停止选曲循环 BGM。
func (b *demoSEBank) StopLoop() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.loopKey = ""
	b.loopApplied = ""
	if b.eng != nil {
		b.eng.StopAuxLoop()
	}
}

// PlayPreviewMono 播放一段任意采样率的单声道 PCM（选曲预览）；重复调用会替换当前预览。
func (b *demoSEBank) PlayPreviewMono(mono []float32, srcRate int, gain float64) {
	if b == nil || !b.ready || b.eng == nil || len(mono) == 0 || srcRate <= 0 {
		return
	}
	devRate := b.devRate
	if st := b.eng.State(); st.DeviceRate > 0 {
		devRate = st.DeviceRate
	}
	res := demoResampleMono(mono, srcRate, devRate)
	if len(res) > 0 {
		b.eng.PlayAuxOneShot(res, gain)
	}
}

// StopPreview 停止当前选曲预览（不影响循环 BGM）。
func (b *demoSEBank) StopPreview() {
	if b != nil && b.eng != nil {
		b.eng.StopAuxOneShot()
	}
}

// Tick 在演示主循环里推进延迟播放队列。
func (b *demoSEBank) Tick() {
	if b == nil || !b.ready {
		return
	}
	now := time.Now().UnixNano()
	b.mu.Lock()
	if b.loopKey != "" && b.loopApplied != b.loopKey && b.eng != nil {
		if s := b.bufs[b.loopKey]; len(s) > 0 {
			b.eng.PlayAuxLoop(s, b.loopGain)
			b.loopApplied = b.loopKey
		}
	}
	if len(b.pending) == 0 {
		b.mu.Unlock()
		return
	}
	var due []demoSEPending
	keep := b.pending[:0]
	for _, p := range b.pending {
		if p.dueNano <= now {
			if len(b.bufs[p.name]) == 0 && !b.loadDone {
				keep = append(keep, p) // 还没解码完，下一帧重试
				continue
			}
			due = append(due, p)
		} else {
			keep = append(keep, p)
		}
	}
	b.pending = keep
	ready := make(map[string][]float32, len(due))
	for _, p := range due {
		if s := b.bufs[p.name]; len(s) > 0 {
			ready[p.name] = s
		}
	}
	b.mu.Unlock()
	for _, p := range due {
		if s := ready[p.name]; len(s) > 0 && b.eng != nil {
			b.eng.PlayEffect(s, p.gain)
		}
	}
}

// Reset 清空尚未触发的延迟音序（重播/倒带时防止旧结算音残留）。
func (b *demoSEBank) Reset() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.pending = nil
	b.mu.Unlock()
}

// demoHitSEName 返回一次判定命中对应的官方 SHOT 音效：
//   - CPU 对手（ev.cpu）用 RIVAL 打击音；
//   - 玩家 JUST / GREAT / GOOD 分别用 SHOT_DEFAULT1 的对应判定音（MISS 不播）。
func demoHitSEName(ev demoHitEv) string {
	if ev.judge == demoJudgeMiss {
		return ""
	}
	if ev.cpu {
		return "shot_rival"
	}
	switch ev.judge {
	case demoJudgeGreat:
		return "shot_great"
	case demoJudgeGood:
		return "shot_good"
	default:
		return "shot_just"
	}
}

// PlayR6 播放一条悠久（6 代）官方 OGG 音效（name 不带扩展名，如 sys_shot_default1_just）。
func (b *demoSEBank) PlayR6(name string, gain float64) {
	if b == nil || name == "" {
		return
	}
	b.Play("r6:"+name, gain)
}

// PlayR6After 延迟播放 6 代官方音效。
func (b *demoSEBank) PlayR6After(name string, delay time.Duration, gain float64) {
	if b == nil || name == "" {
		return
	}
	b.PlayAfter("r6:"+name, delay, gain)
}

// demoSkinSEKey 按当前演示皮肤选择界面音效键：悠久用 r6/se 原版 OGG（"r6:"+r6Name），
// 经典用既有 m4a（classicName）。v3.71：让演示里此前残留的通用按钮/调速音也按皮肤彻底分流。
func demoSkinSEKey(d *demoState, classicName, r6Name string) string {
	if d != nil && d.isReflesia() {
		return "r6:" + r6Name
	}
	return classicName
}

// demoPlayUISound 按演示皮肤播放一条界面/按钮音；d 为空时按经典处理。
func (a *App) demoPlayUISound(d *demoState, classicName, r6Name string, gain float64) {
	if a == nil || a.demoSE == nil {
		return
	}
	if key := demoSkinSEKey(d, classicName, r6Name); key != "" {
		a.demoSE.Play(key, gain)
	}
}

// PlayVoice 立即播放一条官方语音（key = SD_CV_*）。
func (b *demoSEBank) PlayVoice(name string, gain float64) {
	if b == nil {
		return
	}
	b.Play("voice:"+name, gain)
}

// PlayVoiceAfter 延迟播放官方语音（结算结果等）。
func (b *demoSEBank) PlayVoiceAfter(name string, delay time.Duration, gain float64) {
	if b == nil {
		return
	}
	b.PlayAfter("voice:"+name, delay, gain)
}

// playDemoVoice 是 App 侧语音播放入口；无音频设备/未解码时静默忽略。
func (a *App) playDemoVoice(name string, gain float64) {
	if a == nil || a.demoSE == nil || name == "" {
		return
	}
	a.demoSE.PlayVoice(name, gain)
}

func demoDifficultyVoice(diff chart.Difficulty) string {
	switch diff {
	case chart.Basic:
		return "SD_CV_BASIC"
	case chart.Hard, chart.Special:
		return "SD_CV_HARD"
	default:
		return "SD_CV_MEDIUM"
	}
}

// playDemoFinishSE 在演奏完成卡片弹出时排程结算音：窗口 → GRA → 滚分 → NEW（全连）/ CLEAR。
// v3.25：同时播放 Classic 官方语音 RESULT，并按结果延迟播报 FULLCOMBO / EXCELLENT /
// 2P 对战胜负（REDWIN/BLUEWIN/DRAW）。
func (a *App) playDemoFinishSE(d *demoState) {
	b := a.demoSE
	if b == nil || d == nil {
		return
	}
	b.Reset()
	if d.isReflesia() {
		// 悠久（6 代）官方 complete：通关 → sys_stage_clear；全连 → sys_vox_fullcombo；
		// 结算入场/次へ的 sys_common_ok 由 demoTickRFSE 与点击次へ时触发。
		b.PlayR6("sys_stage_clear", 0.66)
		if d.noteCount > 0 && d.maxCombo >= d.noteCount {
			b.PlayR6("sys_vox_fullcombo", 0.72)
		}
		return
	}
	b.Play("se_result_window", 0.55)
	b.PlayAfter("se_gra", 480*time.Millisecond, 0.50)
	b.PlayAfter("se_result_score", 760*time.Millisecond, 0.45)
	fullCombo := d.noteCount > 0 && d.maxCombo >= d.noteCount
	if fullCombo {
		b.PlayAfter("se_new", 1080*time.Millisecond, 0.55)
	} else {
		b.PlayAfter("se_clear", 1080*time.Millisecond, 0.55)
	}
	// 官方语音：先 RESULT，再按成绩播报
	b.PlayVoice("SD_CV_RESULT", 0.62)
	switch {
	case fullCombo:
		b.PlayVoiceAfter("SD_CV_FULLCOMBO", 900*time.Millisecond, 0.68)
	case d.two:
		hst := demoHudStatsAt(d.hits, len(d.hits), true, d.diff)
		if hst.Score[0] > hst.Score[1] {
			b.PlayVoiceAfter("SD_CV_REDWIN", 900*time.Millisecond, 0.68)
		} else if hst.Score[1] > hst.Score[0] {
			b.PlayVoiceAfter("SD_CV_BLUEWIN", 900*time.Millisecond, 0.68)
		} else {
			b.PlayVoiceAfter("SD_CV_DRAW", 900*time.Millisecond, 0.68)
		}
	case demoAllJust(d):
		b.PlayVoiceAfter("SD_CV_EXCELLENT", 900*time.Millisecond, 0.68)
	}
}

// playDemoRFHitSE 悠久（6 代）一次命中的官方音效：
// 本地 JUST/GREAT/GOOD → sys_shot_default1_<判定>；长按/Switch 头另加 long_on 并开启 long_loop；
// CPU 对手（蓝侧）→ sys_shot_default1_rival；长按尾 KEEP → long_end。
func (a *App) playDemoRFHitSE(d *demoState, ev demoHitEv) {
	b := a.demoSE
	if b == nil || d == nil {
		return
	}
	if ev.cpu {
		b.PlayR6("sys_shot_default1_rival", 0.55)
		return
	}
	name := "sys_shot_default1_just"
	switch ev.judge {
	case demoJudgeGreat:
		name = "sys_shot_default1_great"
	case demoJudgeGood:
		name = "sys_shot_default1_good"
	case demoJudgeMiss:
		return
	}
	b.PlayR6(name, 0.60)
	if ev.noteIdx >= 0 && ev.noteIdx < len(d.notes) {
		o := &d.notes[ev.noteIdx]
		if o.kind == demoObjLong || o.kind == demoObjSwitch {
			b.PlayR6("sys_shot_default1_long_on", 0.50)
			if o.endT > d.rfLongHoldUntil {
				d.rfLongHoldUntil = o.endT
			}
			d.rfLongLoopWallMS = time.Now().UnixMilli()
		}
	}
}

// demoTickRFSE 推进 6 代持续/结算音效：长按按住期间约每 280ms 播一次 sys_shot_default1_long_loop
// （对应官方 long_loop 0.29s 时长，每 16 步最多一次）；结算入场时播一次 sys_common_ok。
func (a *App) demoTickRFSE(d *demoState) {
	if a == nil || a.demoSE == nil || d == nil || !d.isReflesia() {
		return
	}
	nowMS := time.Now().UnixMilli()
	if d.phase == demoPlaying && d.now < d.rfLongHoldUntil {
		if nowMS-d.rfLongLoopWallMS >= 280 {
			a.demoSE.PlayR6("sys_shot_default1_long_loop", 0.45)
			d.rfLongLoopWallMS = nowMS
		}
	}
	if d.phase == demoFinished && !d.rfResultOKPlayed {
		if age := a.demoRFResultElapsedMS(d, float64(nowMS)); age >= 0 {
			a.demoSE.PlayR6("sys_common_ok", 0.60)
			d.rfResultOKPlayed = true
		}
	}
}

// demoAllJust 所有玩家侧判定是否全为 JUST（自动演奏为 true；CPU 漏键/MISS 后为 false）。
func demoAllJust(d *demoState) bool {
	if d == nil || len(d.hits) == 0 {
		return false
	}
	for _, ev := range d.hits {
		if ev.cpu {
			continue
		}
		if ev.judge != demoJudgeJust {
			return false
		}
	}
	return true
}
