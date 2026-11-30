package serial

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"motty/internal/shellkind"
)

func TestASerialSessionIsADeviceConsole(t *testing.T) {
	if got := (&Session{}).Kind(); got != shellkind.Console {
		t.Fatalf("Kind() = %v; want a device console", got)
	}
}

func TestParseLine(t *testing.T) {
	for _, test := range []struct {
		text string
		want Settings
		bad  bool
	}{
		{"115200", Settings{Baud: 115200, DataBits: 8, StopBits: 1}, false},
		{"9600 7E2", Settings{Baud: 9600, DataBits: 7, Parity: ParityEven, StopBits: 2}, false},
		{"57600,8,n,1", Settings{Baud: 57600, DataBits: 8, StopBits: 1}, false},
		{" 19200  8o1 ", Settings{Baud: 19200, DataBits: 8, Parity: ParityOdd, StopBits: 1}, false},
		{"", Settings{}, true},
		{"fast", Settings{}, true},
		{"9600 9N1", Settings{}, true},
		{"9600 8X1", Settings{}, true},
		{"9600 8N3", Settings{}, true},
		{"9600 8N", Settings{}, true},
		{"10 8N1", Settings{}, true},
		{"99999999 8N1", Settings{}, true},
	} {
		got, err := ParseLine(test.text, FlowNone)
		if (err != nil) != test.bad || (err == nil && got != test.want) {
			t.Errorf("ParseLine(%q) = %+v, %v; want %+v, bad=%v", test.text, got, err, test.want, test.bad)
		}
	}
	if got := (Settings{Baud: 9600, DataBits: 7, Parity: ParityEven, StopBits: 2}).String(); got != "9600 7E2" {
		t.Errorf("String = %q", got)
	}
	flow, _ := ParseLine("9600", FlowHardware)
	if flow.Flow != FlowHardware {
		t.Error("flow control was dropped")
	}
}

// fakePort is a port the test plays the device on.
type fakePort struct {
	mu       sync.Mutex
	toHost   chan []byte
	fromHost bytes.Buffer
	closed   chan struct{}
}

func newFakePort() *fakePort {
	return &fakePort{toHost: make(chan []byte, 8), closed: make(chan struct{})}
}

func (p *fakePort) Read(buffer []byte) (int, error) {
	select {
	case data, ok := <-p.toHost:
		if !ok {
			return 0, io.ErrUnexpectedEOF
		}
		return copy(buffer, data), nil
	case <-p.closed:
		return 0, io.EOF
	}
}
func (p *fakePort) Write(data []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fromHost.Write(data)
}
func (p *fakePort) received() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fromHost.Len()
}
func (p *fakePort) Close() error {
	select {
	case <-p.closed:
	default:
		close(p.closed)
	}
	return nil
}

func TestASessionMovesBytesBothWaysAndEndsCleanlyWhenClosed(t *testing.T) {
	port := newFakePort()
	session := newSession(port, func() {})
	port.toHost <- []byte("boot ok\r\n")
	deadline := time.Now().Add(2 * time.Second)
	var got []byte
	for time.Now().Before(deadline) && len(got) < 9 {
		got = session.Drain(got)
		time.Sleep(time.Millisecond)
	}
	if string(got) != "boot ok\r\n" {
		t.Fatalf("output %q", got)
	}
	if !session.Write([]byte("help\r")) {
		t.Fatal("input refused")
	}
	for time.Now().Before(deadline) && port.received() < 5 {
		time.Sleep(time.Millisecond)
	}
	session.Close()
	select {
	case <-session.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("not done after Close")
	}
	if session.Err() != nil {
		t.Fatalf("closing is an error: %v", session.Err())
	}
	if session.Write([]byte("x")) {
		t.Fatal("a closed session took input")
	}
}

func TestAnUnpluggedDeviceEndsTheSessionWithAnError(t *testing.T) {
	port := newFakePort()
	session := newSession(port, nil)
	close(port.toHost)
	select {
	case <-session.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("not done when the device went away")
	}
	if err := session.Err(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("Err = %v", err)
	}
}

func TestStartRefusesSettingsThatCannotWork(t *testing.T) {
	if _, err := Start(Config{Device: "x", Settings: Settings{Baud: 1}}); err == nil {
		t.Fatal("a 1 baud line was accepted")
	}
	if _, err := Start(Config{Device: "x", Settings: Settings{Baud: AutoBaud, DataBits: 8, StopBits: 1}}); err == nil {
		t.Fatal("Start accepted AutoBaud without probing")
	}
}

func TestParseLineAutoBaud(t *testing.T) {
	for _, test := range []struct {
		text string
		want Settings
		str  string
		bad  bool
	}{
		{"auto", Settings{Baud: AutoBaud, DataBits: 8, StopBits: 1}, "auto 8N1", false},
		{"AUTO 7E2", Settings{Baud: AutoBaud, DataBits: 7, Parity: ParityEven, StopBits: 2}, "auto 7E2", false},
		{"0 8N1", Settings{}, "", true},
	} {
		got, err := ParseLine(test.text, FlowNone)
		if (err != nil) != test.bad {
			t.Fatalf("ParseLine(%q) err=%v, bad=%v", test.text, err, test.bad)
		}
		if !test.bad {
			if got != test.want || !got.IsAutoBaud() || got.String() != test.str {
				t.Fatalf("ParseLine(%q) = %+v (%q), want %+v (%q)", test.text, got, got.String(), test.want, test.str)
			}
		}
	}
}

func TestScoreProbeOutput(t *testing.T) {
	if got := scoreProbeOutput(nil); got != probeNone {
		t.Fatalf("empty = %v", got)
	}
	if got := scoreProbeOutput([]byte{'x'}); got != probeNone {
		t.Fatalf("single byte = %v, want none", got)
	}
	if got := scoreProbeOutput([]byte{0xfe, 0x00, 0x81, 'a', 0xff, 0x02}); got != probeNone {
		t.Fatalf("garbled bytes = %v, want none", got)
	}
	if got := scoreProbeOutput([]byte("\r\n")); got != probeWeak {
		t.Fatalf("newline echo = %v, want weak", got)
	}
	if got := scoreProbeOutput([]byte("\r\n<Huawei>")); got != probeStrong {
		t.Fatalf("prompt = %v, want strong", got)
	}
	if got := scoreProbeOutput([]byte("欢迎\r\n> ")); got != probeStrong {
		t.Fatalf("utf8 prompt = %v, want strong", got)
	}
}

type probeScriptPort struct {
	*fakePort
	onWrite func([]byte)
}

func (p *probeScriptPort) Write(data []byte) (int, error) {
	n, err := p.fakePort.Write(data)
	if p.onWrite != nil {
		p.onWrite(data)
	}
	return n, err
}

func TestStartAutoProbesBaudAndReplaysPrompt(t *testing.T) {
	var opened []int32
	fastTimings := probeTimings{
		passiveWait: 10 * time.Millisecond,
		activeWait:  80 * time.Millisecond,
		settleWait:  10 * time.Millisecond,
	}
	openPort := func(_ string, settings Settings) (io.ReadWriteCloser, error) {
		opened = append(opened, settings.Baud)
		fp := newFakePort()
		sp := &probeScriptPort{fakePort: fp}
		switch settings.Baud {
		case 115200:
			sp.onWrite = func([]byte) {
				fp.toHost <- []byte{0xfe, 0x00, 0x80, 0xff}
			}
		case 9600:
			sp.onWrite = func([]byte) {
				fp.toHost <- []byte("\r\nSwitch>")
			}
		}
		return sp, nil
	}

	var notified sync.WaitGroup
	notified.Add(1)
	var notifyOnce sync.Once
	session, err := startAutoWith(context.Background(), Config{
		Device:   "COM3",
		Settings: Settings{Baud: AutoBaud, DataBits: 8, StopBits: 1, Flow: FlowHardware},
		Notify:   func() { notifyOnce.Do(notified.Done) },
	}, openPort, []int32{115200, 9600, 38400}, fastTimings)
	if err != nil {
		t.Fatalf("startAutoWith: %v", err)
	}
	defer session.Close()

	if len(opened) != 2 || opened[0] != 115200 || opened[1] != 9600 {
		t.Fatalf("probed order = %v, want [115200 9600]", opened)
	}
	if !session.AutoMatched() {
		t.Fatal("AutoMatched = false, want true")
	}
	wantLine := Settings{Baud: 9600, DataBits: 8, StopBits: 1, Flow: FlowHardware}
	if session.Line() != wantLine {
		t.Fatalf("Line() = %+v, want %+v", session.Line(), wantLine)
	}
	got := session.Drain(nil)
	if string(got) != "\r\nSwitch>" {
		t.Fatalf("replayed output = %q, want %q", got, "\r\nSwitch>")
	}
}

func TestStartAutoFallsBackWhenSilent(t *testing.T) {
	var opened []int32
	fastTimings := probeTimings{
		passiveWait: 5 * time.Millisecond,
		activeWait:  20 * time.Millisecond,
		settleWait:  5 * time.Millisecond,
	}
	openPort := func(_ string, settings Settings) (io.ReadWriteCloser, error) {
		opened = append(opened, settings.Baud)
		return newFakePort(), nil
	}

	session, err := startAutoWith(context.Background(), Config{
		Device:   "COM4",
		Settings: Settings{Baud: AutoBaud, DataBits: 8, StopBits: 1},
	}, openPort, []int32{115200, 9600}, fastTimings)
	if err != nil {
		t.Fatalf("startAutoWith: %v", err)
	}
	defer session.Close()

	if session.AutoMatched() {
		t.Fatal("AutoMatched = true for silent line, want false")
	}
	if session.Line().Baud != Default.Baud {
		t.Fatalf("fallback baud = %d, want %d", session.Line().Baud, Default.Baud)
	}
	if len(opened) != 3 || opened[2] != Default.Baud {
		t.Fatalf("opened = %v, want probes plus fallback %d", opened, Default.Baud)
	}
}

func TestStartAutoHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := startAutoWith(ctx, Config{
		Device:   "COM5",
		Settings: Settings{Baud: AutoBaud, DataBits: 8, StopBits: 1},
	}, func(string, Settings) (io.ReadWriteCloser, error) {
		t.Fatal("openPort called after cancel")
		return nil, nil
	}, []int32{115200, 9600}, defaultProbeTimings)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
