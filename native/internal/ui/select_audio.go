package ui

import (
	"os"
	"time"

	"rbeditor/internal/audio"
	"rbeditor/internal/rb"
)

// selectPreviewMsg 是后台 goroutine 解出的选曲预览 PCM。
type selectPreviewMsg struct {
	gen  int
	path string
	rate int
	pcm  []float32
}

func (a *App) selectAudioBank() *demoSEBank {
	if a == nil {
		return nil
	}
	if a.demoSE == nil || a.demoSE.eng != a.engine {
		a.demoSE = newDemoSEBank(a.engine)
	}
	return a.demoSE
}

// selectEnterAudio 进入选曲画面：播 6 代原版选曲 BGM（循环）＋窗口音＋「MUSIC SELECT」语音，
// 并重置预览状态以请求当前曲目的 pre 预览。
func (a *App) selectEnterAudio() {
	s := a.selectUI
	if s == nil {
		return
	}
	s.preTarget = ""
	s.preGen++
	if b := a.selectAudioBank(); b != nil {
		b.StartLoop(r6BGMBufSelect, 0.40)
		b.PlayR6("sys_window_open", 0.42)
		b.PlayR6After("sys_vox_musicselect", 180*time.Millisecond, 0.78)
	}
	a.selectRequestPreview()
}

// selectPlayReadyBGM 切换到 6 代原版 GMVS 准备画面 BGM（sys_bgm_ready，循环）；
// 对应原版 screen_vs.Enter → PlayBGM("sys_bgm_ready", true)。
func (a *App) selectPlayReadyBGM() {
	if b := a.selectAudioBank(); b != nil {
		b.StartLoop(r6BGMBufReady, 0.40)
	}
}

// selectPlaySelectBGM 从 GMVS 返回选曲时切回 6 代原版选曲 BGM（sys_bgm_music_select，循环）。
func (a *App) selectPlaySelectBGM() {
	if b := a.selectAudioBank(); b != nil {
		b.StartLoop(r6BGMBufSelect, 0.40)
	}
}

// selectLeaveAudio 离开选曲画面（进入游戏/编辑或退出选曲）：停循环 BGM 与预览。
func (a *App) selectLeaveAudio() {
	s := a.selectUI
	if s != nil {
		s.preGen++
		s.preTarget = ""
		s.preBusy = false
	}
	if b := a.demoSE; b != nil {
		b.StopLoop()
		b.StopPreview()
	}
}

// selectStopPreviewAudio 仅停止当前预览（例如开始载入游戏时），保留选曲 BGM。
func (a *App) selectStopPreviewAudio() {
	if b := a.demoSE; b != nil {
		b.StopPreview()
	}
}

// selectRequestPreview 在选中曲目变化时请求其 .rb 包内的 pre 预览音频。
// 需等约 220ms 防抖；仅 .rb 包有 pre，.ply/.rbproj 没有预览则保持安静。
func (a *App) selectRequestPreview() {
	s := a.selectUI
	if s == nil || !s.active || s.starting || s.ready {
		return
	}
	want := ""
	if so := a.selectActiveSong(); so != nil && so.Kind == "rb" {
		want = so.Path
	}
	if want == s.preTarget {
		return
	}
	s.preTarget = want
	s.preGen++
	s.preBusy = false
	if b := a.demoSE; b != nil {
		b.StopPreview()
	}
	if want == "" {
		return
	}
	if s.preCachePath == want && len(s.preCachePCM) > 0 {
		if b := a.demoSE; b != nil {
			b.PlayPreviewMono(s.preCachePCM, s.preCacheRate, 0.58)
		}
		return
	}
	s.preDue = time.Now().Add(220 * time.Millisecond)
}

// selectTickPreview 在选曲主循环中处理预览：到点后在后台提取并解码 pre，再在该曲仍选中时播放。
func (a *App) selectTickPreview() {
	s := a.selectUI
	if s == nil {
		return
	}
	if b := a.demoSE; b != nil {
		// 推进延迟音效（窗口音后的 MUSIC SELECT 语音等）与循环 BGM 起播。
		b.Tick()
	}
	if s.preCh == nil {
		s.preCh = make(chan selectPreviewMsg, 8)
	}
	for {
		select {
		case m := <-s.preCh:
			if m.gen != s.preGen {
				continue
			}
			s.preBusy = false
			if len(m.pcm) == 0 {
				continue
			}
			s.preCachePath, s.preCachePCM, s.preCacheRate = m.path, m.pcm, m.rate
			if m.path == s.preTarget && !s.starting && !s.ready {
				if b := a.demoSE; b != nil {
					b.PlayPreviewMono(m.pcm, m.rate, 0.58)
				}
			}
		default:
			goto drained
		}
	}
drained:
	if s.starting || s.ready || s.preTarget == "" || s.preBusy {
		return
	}
	if s.preCachePath == s.preTarget && len(s.preCachePCM) > 0 {
		return
	}
	if time.Now().Before(s.preDue) {
		return
	}
	gen, path := s.preGen, s.preTarget
	s.preBusy = true
	ch := s.preCh
	go func() {
		msg := selectPreviewMsg{gen: gen, path: path}
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			if pre, err := rb.ExtractPreview(data); err == nil && len(pre) > 0 {
				if dec, err := audio.DecodeAudio(pre); err == nil && dec != nil && dec.Frames > 0 && len(dec.Channels) > 0 {
					msg.rate = dec.SampleRate
					if len(dec.Channels) > 1 {
						mono := make([]float32, dec.Frames)
						for i := 0; i < dec.Frames; i++ {
							mono[i] = 0.5 * (dec.Channels[0][i] + dec.Channels[1][i])
						}
						msg.pcm = mono
					} else {
						msg.pcm = append([]float32(nil), dec.Channels[0]...)
					}
				}
			}
		}
		select {
		case ch <- msg:
		default:
		}
	}()
}
