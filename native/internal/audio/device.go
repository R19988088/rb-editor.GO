package audio

// deviceFormat 是音频输出设备协商后的混音格式。
type deviceFormat struct {
	SampleRate int
	Channels   int
	Bits       int
	IsFloat    bool
}