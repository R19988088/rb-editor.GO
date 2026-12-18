// Package audio 实现纯 Go 音频引擎：
//   - 解码：M4A/AAC-LC（纯 Go aacm4a）与 WAV（PCM 8/16/24/32、float32/64）
//   - 输出：WASAPI 共享模式（设备混音格式，float32/int16/int32）
//   - 传输：play / pause / seek / nudge / resync / scroll 状态机与平滑时钟，语义逐条对齐 web-src/src/App.tsx
//   - 混音：BGM 倍速重采样、音乐/打击音独立增益平滑（τ=0.01s）、样本级精确打击音排程
//   - 可视化数据：波形包络（waveform.ts）与三频段频谱（spectrum.ts），与 TS 输出逐位一致
package audio
