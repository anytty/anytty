package runtime

import (
	"bytes"
	"sync"
	"testing"
	"time"

	wire "github.com/anytty/anytty/proto/ui"
	pb "github.com/anytty/anytty/proto/ui/protobuf"
)

type gatedWriter struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	started chan struct{}
	release chan struct{}
}

func newGatedWriter() *gatedWriter {
	return &gatedWriter{started: make(chan struct{}, 1), release: make(chan struct{})}
}

func (w *gatedWriter) Write(p []byte) (int, error) {
	select {
	case w.started <- struct{}{}:
	default:
	}
	<-w.release
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func (w *gatedWriter) Bytes() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]byte(nil), w.buf.Bytes()...)
}

func TestOutboundWriterCoalescesAndPreservesControl(t *testing.T) {
	w := newGatedWriter()
	o := newOutboundWriter(w, 1<<20, 1)
	defer o.close()
	if err := o.enqueue(wire.TypeEvent, &pb.Event{Event: &pb.Event_Notice{Notice: &pb.NoticeEvent{Message: "one"}}}, outputCoalescible, "notice"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.started:
	case <-time.After(time.Second):
		t.Fatal("writer did not start")
	}
	// The first frame is in the blocked writer, so the bounded queue contains
	// one notice. The next notice replaces it instead of growing the queue.
	if err := o.enqueue(wire.TypeEvent, &pb.Event{Event: &pb.Event_Notice{Notice: &pb.NoticeEvent{Message: "two"}}}, outputCoalescible, "notice"); err != nil {
		t.Fatal(err)
	}
	// Control frames never wait for capacity: they evict the oldest coalescible
	// frame (the queued "two" notice) so a slow program cannot delay a
	// RESPONSE or freeze the caller.
	done := make(chan error, 1)
	go func() {
		done <- o.enqueue(wire.TypeResponse, &pb.Response{RequestId: 7, Epoch: 1, Ok: true}, outputControl, "response")
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("control enqueue blocked on a full queue")
	}
	close(w.release)

	var types []wire.Type
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		types = types[:0]
		dec := wire.NewDecoder(bytes.NewReader(w.Bytes()), wire.RoleProgram, 0)
		for {
			typ, _, err := dec.Decode()
			if err != nil {
				break
			}
			types = append(types, typ)
		}
		if len(types) >= 2 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if len(types) != 2 || types[0] != wire.TypeEvent || types[1] != wire.TypeResponse {
		t.Fatalf("written frame types = %v, want one event then response", types)
	}
	if got := o.dropped.snapshot(); got.Other != 1 {
		t.Fatalf("coalescible drop count = %+v, want one dropped notice", got)
	}
}

// TestSendEventDoesNotBlockWhenOutboundFull pins the frame-loop contract: a
// program that stops reading must make EVENT delivery lossy, not block the
// caller that holds the session lock.
func TestSendEventDoesNotBlockWhenOutboundFull(t *testing.T) {
	w := newGatedWriter()
	s := NewSession(Options{ViewID: "v", Cols: 80, Rows: 24, OutputQueue: 2}, bytes.NewReader(nil), w)
	defer s.Close()
	if err := s.SendHello(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.started:
	case <-time.After(time.Second):
		t.Fatal("queued writer did not start")
	}
	start := time.Now()
	for i := 0; i < 1000; i++ {
		if err := s.sendEventLocked(&pb.Event{Event: &pb.Event_Key{Key: &pb.KeyEvent{Id: "ev-key", Key: "a"}}}); err != nil {
			t.Fatal(err)
		}
		if err := s.sendEventLocked(&pb.Event{Event: &pb.Event_Paste{Paste: &pb.PasteEvent{Id: "ev-paste", Text: "x"}}}); err != nil {
			t.Fatal(err)
		}
		if err := s.sendEventLocked(&pb.Event{Event: &pb.Event_Mouse{Mouse: &pb.MouseEvent{Action: "press", Node: "n"}}}); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("3k events took %v with a blocked program, want non-blocking drops", elapsed)
	}
	drops := s.OutputDrops()
	if drops.Key == 0 || drops.Paste == 0 || drops.Mouse == 0 {
		t.Fatalf("drop counters = %+v, want key/paste/mouse all counted", drops)
	}
	close(w.release)
}

func TestSessionOutputQueueBoundsSlowProgram(t *testing.T) {
	w := newGatedWriter()
	s := NewSession(Options{ViewID: "bench", Cols: 80, Rows: 24, OutputQueue: 4}, bytes.NewReader(nil), w)
	if err := s.SendHello(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.started:
	case <-time.After(time.Second):
		t.Fatal("queued writer did not start")
	}
	start := time.Now()
	for i := 0; i < 10000; i++ {
		if err := s.SendNotice("info", "notice"); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("10k coalescible notices took %v with a blocked reader", elapsed)
	}
	close(w.release)
	s.Close()
}

// TestSetSourcesReportsLostSnapshot pins the retry contract: when the program
// is not reading, a sources snapshot is reported as lost instead of being
// silently forgotten, so the host can republish it on a later frame.
func TestSetSourcesReportsLostSnapshot(t *testing.T) {
	w := newGatedWriter()
	s := NewSession(Options{ViewID: "v", Cols: 80, Rows: 24, OutputQueue: 2}, bytes.NewReader(nil), w)
	defer s.Close()
	if err := s.SendHello(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.started:
	case <-time.After(time.Second):
		t.Fatal("queued writer did not start")
	}
	for i := 0; i < 100; i++ {
		_ = s.sendEventLocked(&pb.Event{Event: &pb.Event_Key{Key: &pb.KeyEvent{Id: "ev", Key: "a"}}})
	}
	items := []*pb.Source{{Id: "terminal:local:main", Kind: "terminal"}}
	if err := s.SetSources(items); err != nil {
		t.Fatal(err)
	}
	if !s.SourcesLost() {
		t.Fatal("sources snapshot enqueued into a full queue was not reported lost")
	}
	close(w.release)
	deadline := time.Now().Add(2 * time.Second)
	for s.SourcesLost() {
		if time.Now().After(deadline) {
			t.Fatal("sources snapshot never became deliverable")
		}
		time.Sleep(time.Millisecond)
		if err := s.SetSources(items); err != nil {
			t.Fatal(err)
		}
	}
}
