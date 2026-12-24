# rb-editor.GO — RB 谱面编辑器 · 纯 Go 原生 Windows 桌面版

把 [RB 谱面编辑器](https://rb-editor.pages.dev/) 重写为**纯 Go 原生桌面应用**：Win32 + Direct2D / DirectWrite 自绘界面与谱面，**不使用 WebView2，也不使用任何浏览器内核**，不依赖 cgo，单个 `RBEditor.exe` 双击即用，完全离线。

- 本仓库：<https://github.com/R19988088/rb-editor.GO>
- **上游项目（Upstream）**：[LingFeng-bbben/rb-editor](https://github.com/LingFeng-bbben/rb-editor) —— 原版网页版（React 19 + TypeScript + Vite），在线版 <https://rb-editor.pages.dev/>
- 谱面格式参考（Upstream）：[LingFeng-bbben/reflect-beat-plus-rb-format](https://github.com/LingFeng-bbben/reflect-beat-plus-rb-format)
- 许可证：[GPL-3.0-or-later](LICENSE)（继承上游 `rb-editor`）

> 与上游的关系：界面布局、交互逻辑、谱面数据格式与 `.rb` / `.rbproj` 读写规则均以上游 `LingFeng-bbben/rb-editor` 为准，逐项移植并做双端对拍；窗口、控件、文本输入（IMM32）、渲染（Direct2D）、音频输出（WASAPI）全部用 Go 重新实现。本仓库不是上游的 GitHub Fork，上游以本 README 与 git remote `upstream` 标记。

## 当前版本：v1.6.0（P0–P9.5）

- **界面**：顶栏菜单 / 左侧工具栏 / 中央双人谱面舞台 / 底部播放条 / 右键菜单 / 三个对话框（歌曲信息、封面、导出）全部原生绘制；窗口可自由拉伸，布局按参照版自适应；PerMonitorV2 DPI。
- **谱面编辑**：2 组 11 个菜单命令、3 个难度页签、11 档量化、7 种工具、全部快捷键与鼠标手势、框选/复制粘贴/撤销重做、拍号分段（默认 4/4，点击小节线在左侧改 5/4、1/6 等）、Ctrl+拖拽小节线拉伸并按比例重算 BPM；顶部 3 个难度页签显示**各自的难度等级（1–12，来自 `info.Levels`）**，在页签上左右拖拽即可调整（每 8 px 一级，钳到 1..12），没拖动的点击仍切换难度。
- **右侧信息栏与悬停提示**：歌曲 7 个字段（歌曲 ID / 曲名 / 曲名读音 / 作者名 / 作者读音 / 最低 BPM / 最高 BPM）实时写回工程、**谱面 BPM**（当前难度时间 0 的初始 BPM，回车/失焦提交，改 BPM 事件并联动最低/最高 BPM，可撤销）、**谱面 offset**（每个难度一份：该难度谱面时间 0 对应的音频毫秒，默认 1500，不设上下限；在字段上**左右拖拽调数值**（1 px = 1 ms）、**双击进入文本编辑**，整次拖拽/提交记一步撤销；调节时**音频/波形显示位置不动**，只让谱面（黄色 BPM 起始线、网格与音符）相对音频移动；**offset 前面的音频可滚轮/拖动/进度条滚动查看并播放**，不会卡在谱面时间 0；播放/暂停/继续始终以界面当前停住的播放头位置为准（含 offset 前负时间），忽略引擎内部独立记录的旧进度；底栏右端播放倍速为 `− [数值] ＋` 步进控件（每次 ±0.1x，范围 0.1x–1.0x，与左下缩放栏同款视觉）；顶部菜单栏、左侧工具栏（含各卡片标题、侧轨静音按钮）、播放条、缩放栏与歌曲信息弹窗字段悬停时显示提示框（含 Github、皮肤切换、难度页签拖拽调等级说明），超长自动折行并避让窗口边界；歌曲信息弹窗的难度 Basic / Medium / Hard 聚焦时弹出 3×5 的 1–15 快捷建议网格（对齐网页版 datalist），点击即填入，仍可手动输入任意数字，Esc 仅收起建议不关闭弹窗；已加载/保存过的工程 `Ctrl+S` 直接写回原 `.rbproj`，不再弹保存对话框；游戏演示（经典/悠久皮肤）从音频开头预卷起播，调节 offset 后也不会裁切开头音频）、音频路径输入与拖拽载入（常见音频自动转标准 M4A）、「偏移补偿」（额外音频偏移，默认 70 ms；有效音频偏移 = 谱面 offset + 偏移补偿，编辑器播放、导出与演示模式统一生效）。
- **数据与兼容**：`.rb` 明文包 + K1/K2 加密包 + 旧版 RBFF v6/v7；`.rbproj` 工程存读；谱包解密兼容见进度文档。
- **音频**：WASAPI 输出 + 波形/频谱；解码支持 M4A/AAC-LC、MP3、FLAC、Ogg Vorbis、WAV（全部纯 Go）；**拖入或输入路径载入常见音频（MP3 / FLAC / Ogg / WAV / 非 mp42 的 M4A）会自动转为游戏客户端要求的标准 M4A**（AAC-LC 44.1 kHz 立体声 **384 kbps**（原 128 kbps 的 3 倍，保留更多高频/瞬态）、`ftyp mp42`、无 `edts/sgpd/sbgp`、ASC `12 10`）再存入工程，toast 提示「已转为游戏 M4A」。
- **编辑页性能**：DirectWrite 文本布局缓存、线性/径向渐变画刷缓存、圆角/圆环/竖虚线改用 D2D 原生图元、波形分块缓存复用预乘 BGRA 缓冲（滚动换块零分配）、`MarkSim` 去除字符串分配；实测真实谱面播放滚动 900 帧平均帧绘制 6.5 ms / P95 9.8 ms（优化前平均 25 ms / P95 28 ms）。Windows 产物以 `-H=windowsgui` 构建，启动不弹控制台黑窗。
- **产物**：`native/build/RBEditor.exe`（31,643,136 字节，Windows GUI 子系统、启动无控制台弹窗；SHA-256 `7963A4F10BE74B92A9BA551C9E239B8045D05E235EED72F760682992678BB178`）。

下载：见 [Releases](https://github.com/R19988088/rb-editor.GO/releases)（`RBEditor-native-v1.6.0-win64.zip`，内含 exe、README、验收报告）。

## 构建与测试

需要 Windows 10/11 x64 与 Go 1.27+（纯 Go，无 cgo，无第三方运行时）。

```powershell
cd native
go build -trimpath -ldflags '-H=windowsgui -s -w' -o .\build\RBEditor.exe .\cmd\rbeditor
go test ./internal/audio/ ./internal/chart/ ./internal/rb/ ./internal/ui/ -count=1
```

## 目录结构

```
README.md                    本文件（项目总览 / 上游标记）
LICENSE                      GPL-3.0-or-later（继承自上游 rb-editor）
原生重写进度计划.md           P0–P9 计划、验收定义与完成记录
验收报告-原生版.md            v1.3.0 验收报告（功能对照 / 已知差异）
native/                      纯 Go 原生版工程（当前版本）
  cmd/rbeditor/              程序入口 + 图标/清单资源
  internal/win32/            Win32 / Direct2D / DirectWrite / WIC / IMM32 / WASAPI 封装
  internal/render/           Direct2D 渲染器、SVG 路径、图片、文字度量
  internal/ui/               控件、事件路由、菜单/工具栏/侧栏/对话框/自绘输入
  internal/chart/            谱面纯逻辑（放置/选择/拍号/网格/拉伸…）
  internal/rb/               RB 格式层（rbff/blowfish/package/export/projFile/validate）
  internal/audio/            音频引擎（WASAPI/解码/排程/波形/频谱/游戏 M4A 转码）
  parity/                    对拍工具、黄金集与验收截图（checklist.md 为对照清单）
  README.md                  原生版详细说明
```

说明：`web-src/`（上游网页版源码的本地检出）与旧版 WebView2 外壳不随本仓库提交，仅作对拍参考。

## 相关链接

- 上游网页版源码：<https://github.com/LingFeng-bbben/rb-editor>
- 上游在线版：<https://rb-editor.pages.dev/>
- 谱面格式文档：<https://github.com/LingFeng-bbben/reflect-beat-plus-rb-format>