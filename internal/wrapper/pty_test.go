package wrapper

import "testing"

func TestRingBufferTreatsCarriageReturnAsRepaint(t *testing.T) {
	ring := NewRingBuffer(10)

	ring.WriteChunk([]byte("Thinking"))
	ring.WriteChunk([]byte("\rThinking..."))
	ring.WriteChunk([]byte("\rDone\nFinal line\n"))

	got := ring.Snapshot()
	want := "Done\nFinal line"
	if got != want {
		t.Fatalf("unexpected snapshot\nwant: %q\ngot:  %q", want, got)
	}
}

func TestRingBufferPreservesCRLFAsSingleLineBreak(t *testing.T) {
	ring := NewRingBuffer(10)

	ring.WriteChunk([]byte("hello\r\nworld\r\n"))

	got := ring.Snapshot()
	want := "hello\nworld"
	if got != want {
		t.Fatalf("unexpected CRLF snapshot\nwant: %q\ngot:  %q", want, got)
	}
}
