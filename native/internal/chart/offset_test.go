package chart

import (
	"math"
	"testing"
)

func TestNoteOffsetDefaultClampAndRead(t *testing.T) {
	if got := NoteOffsetOf(nil); got != DefaultNoteOffset {
		t.Fatalf("nil ChartData noteOffset got %v want %v", got, DefaultNoteOffset)
	}
	c := &ChartData{}
	if got := NoteOffsetOf(c); got != DefaultNoteOffset {
		t.Fatalf("未设置 noteOffset got %v want %v", got, DefaultNoteOffset)
	}
	v := 177.0
	c.NoteOffset = &v
	if got := NoteOffsetOf(c); got != 177 {
		t.Fatalf("noteOffset got %v want 177", got)
	}
	nan := math.NaN()
	c.NoteOffset = &nan
	if got := NoteOffsetOf(c); got != DefaultNoteOffset {
		t.Fatalf("NaN noteOffset got %v want default %v", got, DefaultNoteOffset)
	}
	if ClampNoteOffset(-10) != MinNoteOffset || ClampNoteOffset(MaxNoteOffset+100) != MaxNoteOffset || ClampNoteOffset(123.6) != 124 {
		t.Fatalf("ClampNoteOffset 结果不对: %v %v %v", ClampNoteOffset(-10), ClampNoteOffset(MaxNoteOffset+100), ClampNoteOffset(123.6))
	}
	if ClampNoteOffset(math.NaN()) != DefaultNoteOffset {
		t.Fatalf("ClampNoteOffset(NaN) got %v want default", ClampNoteOffset(math.NaN()))
	}
}
