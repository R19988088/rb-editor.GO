package ui

import (
	"os"
	"path/filepath"
	"strings"
)

// ── 音频外部载入（右侧栏路径输入 / 拖拽文件）─────────────────────────────

type pendingAudioLoad struct {
	path string
	name string
	data []byte
}

// sniffAudio 按文件头判断是否是可解码的音频（M4A/AAC 容器、Ogg、FLAC、MP3 或 WAV）。
func sniffAudio(data []byte) bool {
	if len(data) < 12 {
		return false
	}
	if string(data[4:8]) == "ftyp" {
		return true
	}
	if string(data[0:4]) == "OggS" || string(data[0:4]) == "fLaC" {
		return true
	}
	// MP3：ID3v2 标签开头，或 MPEG 音频帧同步（layer 位非 00，区别于 ADTS AAC）
	if string(data[0:3]) == "ID3" || (data[0] == 0xFF && data[1]&0xE0 == 0xE0 && data[1]&0x06 != 0) {
		return true
	}
	return string(data[0:4]) == "RIFF" && string(data[8:12]) == "WAVE"
}

// loadAudioFromPath 从磁盘读取音频并异步解码；成功后替换工程音频并更新右侧栏路径。
// 读取/格式错误只提示，不会破坏当前已载入的音频。
func (a *App) loadAudioFromPath(path string) bool {
	p := strings.TrimSpace(path)
	p = strings.Trim(p, `"`)
	if p == "" {
		return false
	}
	data, err := os.ReadFile(p)
	if err != nil {
		a.showToast("音频加载失败："+err.Error(), true)
		return false
	}
	if len(data) == 0 {
		a.showToast("音频加载失败：文件为空", true)
		return false
	}
	if !sniffAudio(data) {
		a.pendingAudio = nil
		a.resetAudioInputText()
		a.showToast("音频加载失败：不支持的音频格式（支持 M4A/AAC、MP3、FLAC、Ogg Vorbis 与 WAV）", true)
		return false
	}
	a.pendingAudio = &pendingAudioLoad{path: p, name: filepath.Base(p), data: data}
	a.startAudioLoad(data, true)
	return true
}

// resetAudioInputText 把右侧音频路径框还原为工程当前记录的路径。
func (a *App) resetAudioInputText() {
	if len(a.rpInputs) == rpInputCount && a.rpFocus != rpAudioIdx {
		a.rpInputs[rpAudioIdx].SetText(a.project.audioPath)
	}
}

// DropFiles 处理系统拖放（WM_DROPFILES）：.rb / .rbproj 走导入/打开，其余按音频尝试载入。
func (a *App) DropFiles(paths []string) {
	if a.r == nil || len(paths) == 0 {
		return
	}
	if a.modal != nil || a.prompt != nil {
		return
	}
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".rb":
			if !a.confirmDiscard() {
				return
			}
			data, err := os.ReadFile(p)
			if err != nil {
				a.showToast("导入失败："+err.Error(), true)
				return
			}
			if err := a.importRBBytes(data); err != nil {
				a.showToast("导入失败："+err.Error(), true)
				return
			}
			a.project.lastDir = filepath.Dir(p)
			a.showToast("已导入 "+filepath.Base(p), false)
			return
		case ".rbproj":
			if !a.confirmDiscard() {
				return
			}
			data, err := os.ReadFile(p)
			if err != nil {
				a.showToast("打开工程失败："+err.Error(), true)
				return
			}
			if err := a.openProjectBytes(data); err != nil {
				a.showToast("打开工程失败："+err.Error(), true)
				return
			}
			a.project.lastDir = filepath.Dir(p)
			a.project.projPath = p
			a.project.lastRuby = p
			a.showToast("已打开 "+filepath.Base(p), false)
			return
		default:
			// 其余文件：先按音频尝试（内部会按文件头校验格式并提示）
			info, err := os.Stat(p)
			if err != nil || info.IsDir() {
				a.showToast("音频加载失败：不是有效文件", true)
				return
			}
			a.loadAudioFromPath(p)
			return
		}
	}
}

// rpBlurAll 让右侧栏所有输入框失焦（不清空文本；下一次绘制会跟随工程数据刷新）。
func (a *App) rpBlurAll() {
	a.rpFocus = -1
	for _, in := range a.rpInputs {
		if in != nil {
			in.selDrag = false
		}
	}
}
