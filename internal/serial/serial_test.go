package serial

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"testing"
	"testing/synctest"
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
	p.Stop()
	return nil
}

// Stop ends a blocked read, as a real port does when the session is closed.
func (p *fakePort) Stop() {
	select {
	case <-p.closed:
	default:
		close(p.closed)
	}
}

func TestASessionMovesBytesBothWaysAndEndsCleanlyWhenClosed(t *testing.T) {
	port := newFakePort()
	session := newSession(port, "/dev/tty-test", func() {})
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

func TestSessionWakesWhenRejectedInputCanBeRetried(t *testing.T) {
	for _, limit := range []struct {
		name  string
		slots int
		size  int
	}{
		{"bytes", 2, maxPendingInput},
		{"slots", 1, 1},
	} {
		t.Run(limit.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				port := newFakePort()
				wakes := 0
				session := &Session{
					port: port, notify: func() { wakes++ },
					input: make(chan []byte, limit.slots), done: make(chan struct{}),
				}
				defer close(session.done)
				report := []byte("\x1b[O")
				if !session.Write(make([]byte, limit.size)) || session.Write(report) || wakes != 0 {
					t.Fatal("full queue should reject the focus report without waking")
				}
				go session.writeLoop()
				synctest.Wait()
				if wakes != 1 || !session.Write(report) {
					t.Fatalf("queue freed space with %d wake(s)", wakes)
				}
				synctest.Wait()
				if !bytes.Equal(port.fromHost.Bytes()[limit.size:], report) || wakes != 1 {
					t.Fatalf("device received %d bytes, wakes = %d", port.received(), wakes)
				}
			})
		})
	}
}

// slowPort is a device whose release waits, as a Bluetooth serial port's close
// does for as long as its link takes to drop.
type slowPort struct {
	*fakePort
	closing chan struct{}
	release chan struct{}
}

func (p *slowPort) Close() error {
	close(p.closing)
	<-p.release
	return p.fakePort.Close()
}

func TestCloseDoesNotWaitForTheDeviceToLetGo(t *testing.T) {
	port := &slowPort{fakePort: newFakePort(), closing: make(chan struct{}), release: make(chan struct{})}
	var once sync.Once
	release := func() { once.Do(func() { close(port.release) }) }
	t.Cleanup(release)
	session := newSession(port, "/dev/tty-test", nil)

	// Close is what the window thread runs when the tab goes: it must come back
	// while the driver still holds the port, not freeze the window with it.
	closed := make(chan struct{})
	go func() {
		session.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("Close waited for the device")
	}
	select {
	case <-port.closing:
	case <-time.After(2 * time.Second):
		t.Fatal("the reader did not release the port")
	}
	select {
	case <-session.Done():
		t.Fatal("Done closed while the device was still open")
	default:
	}
	if session.Write([]byte("x")) {
		t.Fatal("a closed session took input")
	}
	release()
	select {
	case <-session.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("the session did not end once the port was released")
	}
	if err := session.Err(); err != nil {
		t.Fatalf("closing is an error: %v", err)
	}
}

// A new session must not reach the device while the previous one is still
// letting go of it. A driver holds the port until its close returns, and an
// exclusive COM port refuses an open issued meanwhile with access denied: that
// is what made disconnecting a Bluetooth serial line and connecting again fail.
func TestANewSessionWaitsForThePreviousPortToBeReleased(t *testing.T) {
	port := &slowPort{fakePort: newFakePort(), closing: make(chan struct{}), release: make(chan struct{})}
	var once sync.Once
	release := func() { once.Do(func() { close(port.release) }) }
	t.Cleanup(release)
	previous := newSession(port, "/dev/tty-wait", nil)
	previous.Close()
	select {
	case <-port.closing:
	case <-time.After(2 * time.Second):
		t.Fatal("the reader never started releasing the port")
	}

	next := make(chan *Session, 1)
	failure := make(chan error, 1)
	go func() {
		opened, err := start(context.Background(), Config{Device: "/dev/tty-wait", Settings: Default}, func(string, Settings) (device, error) {
			return newFakePort(), nil
		})
		if err != nil {
			failure <- err
			return
		}
		next <- opened
	}()
	select {
	case opened := <-next:
		opened.Close()
		t.Fatal("opened the device while the previous session was still releasing it")
	case err := <-failure:
		t.Fatalf("open failed while waiting: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	release()
	select {
	case opened := <-next:
		opened.Close()
	case err := <-failure:
		t.Fatalf("open failed after the release: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("the device was never opened after it was released")
	}
}

// A caller that gives up, because its tab went away, must not open the device
// afterwards: that would take the port for a connection nobody is waiting for.
func TestAWaitingOpenGivesUpWhenTheCallerEnds(t *testing.T) {
	port := &slowPort{fakePort: newFakePort(), closing: make(chan struct{}), release: make(chan struct{})}
	var once sync.Once
	release := func() { once.Do(func() { close(port.release) }) }
	t.Cleanup(release)
	previous := newSession(port, "/dev/tty-wait", nil)
	previous.Close()
	select {
	case <-port.closing:
	case <-time.After(2 * time.Second):
		t.Fatal("the reader never started releasing the port")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opened := make(chan error, 1)
	openCalled := make(chan struct{}, 1)
	go func() {
		_, err := start(ctx, Config{Device: "/dev/tty-wait", Settings: Default}, func(string, Settings) (device, error) {
			openCalled <- struct{}{}
			return newFakePort(), nil
		})
		opened <- err
	}()
	select {
	case <-openCalled:
		t.Fatal("opened the device before the previous session released it")
	case <-time.After(100 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-opened:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v; want the cancelled wait", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the open did not give up after the caller ended")
	}
	release()
	select {
	case <-openCalled:
		t.Fatal("opened the device after the caller had ended")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestAnUnpluggedDeviceEndsTheSessionWithAnError(t *testing.T) {
	port := newFakePort()
	session := newSession(port, "/dev/tty-test", nil)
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

// failingPort is a device whose reads stay quiet while its writes fail, as a
// line whose driver has gone away under the session does.
type failingPort struct {
	*fakePort
	err error
}

func (p *failingPort) Write([]byte) (int, error) { return 0, p.err }

// A port that no longer takes writes must end the session with that reason.
// Leaving it open would keep a tab that still looks connected, silently drop
// everything the user types, and leave no trace in the connection log.
func TestAFailedWriteEndsTheSessionWithItsReason(t *testing.T) {
	reason := errors.New("input/output error")
	port := &failingPort{fakePort: newFakePort(), err: reason}
	session := newSession(port, "/dev/tty-test", nil)
	if !session.Write([]byte("root\r")) {
		t.Fatal("input refused")
	}
	select {
	case <-session.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("a failed write left the session open")
	}
	err := session.Err()
	var pathErr *os.PathError
	if !errors.Is(err, reason) || !errors.As(err, &pathErr) || pathErr.Op != "write" || pathErr.Path != "/dev/tty-test" {
		t.Fatalf("Err = %v; want the write error naming the port", err)
	}
	if session.Write([]byte("x")) {
		t.Fatal("a session whose writer failed took more input")
	}
}

func TestStartRefusesSettingsThatCannotWork(t *testing.T) {
	if _, err := Start(context.Background(), Config{Device: "x", Settings: Settings{Baud: 1}}); err == nil {
		t.Fatal("a 1 baud line was accepted")
	}
	if _, err := Start(context.Background(), Config{Device: "x", Settings: Settings{Baud: AutoBaud, DataBits: 8, StopBits: 1}}); err == nil {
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
