package serial

import (
	"context"
	"time"
	"unicode"
	"unicode/utf8"
)

// ProbeBaudRates is the order StartAuto tries when detecting a device's baud
// rate: the two most common console rates first, then the remaining presets.
var ProbeBaudRates = []int32{115200, 9600, 38400, 57600, 19200, 4800, 2400, 1200, 230400, 460800, 921600}

const (
	probePassiveWait = 60 * time.Millisecond
	probeActiveWait  = 220 * time.Millisecond
	probeSettleWait  = 50 * time.Millisecond
)

type probeScore uint8

const (
	probeNone probeScore = iota
	probeWeak
	probeStrong
)

type probeTimings struct {
	passiveWait time.Duration
	activeWait  time.Duration
	settleWait  time.Duration
}

var defaultProbeTimings = probeTimings{
	passiveWait: probePassiveWait,
	activeWait:  probeActiveWait,
	settleWait:  probeSettleWait,
}

// StartAuto opens the port, probing common baud rates when config.Settings
// uses AutoBaud. Captured prompt/banner bytes from the winning probe are
// preserved at the head of the session output. If no rate receives a readable
// response, it falls back to Default.Baud so silent or booting devices can still
// be observed.
func StartAuto(ctx context.Context, config Config) (*Session, error) {
	return startAutoWith(ctx, config, open, ProbeBaudRates, defaultProbeTimings)
}

func startAutoWith(
	ctx context.Context,
	config Config,
	openPort func(string, Settings) (device, error),
	rates []int32,
	timings probeTimings,
) (*Session, error) {
	if !config.Settings.IsAutoBaud() {
		if err := config.Settings.Validate(); err != nil {
			return nil, err
		}
		port, err := openPort(config.Device, config.Settings)
		if err != nil {
			return nil, err
		}
		session := newSession(port, config.Device, config.Notify)
		session.setLine(config.Settings, false)
		return session, nil
	}
	if err := config.Settings.ValidateLine(); err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}

	var bestBaud int32
	var bestData []byte
	for _, baud := range rates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		candidate := config.Settings
		candidate.Baud = baud
		session, data, score, err := probeSingleBaud(ctx, config.Device, candidate, openPort, timings)
		if err != nil {
			return nil, err
		}
		if score == probeStrong {
			session.attach(config.Notify, candidate, true, data)
			return session, nil
		}
		if score == probeWeak && bestBaud == 0 {
			bestBaud = baud
			bestData = data
		}
		session.Close()
		<-session.Done()
	}

	fallbackBaud := Default.Baud
	matched := false
	var replay []byte
	if bestBaud != 0 {
		fallbackBaud = bestBaud
		matched = true
		replay = bestData
	}
	finalSettings := config.Settings
	finalSettings.Baud = fallbackBaud
	port, err := openPort(config.Device, finalSettings)
	if err != nil {
		return nil, err
	}
	session := newSession(port, config.Device, config.Notify)
	session.attach(config.Notify, finalSettings, matched, replay)
	return session, nil
}

func probeSingleBaud(
	ctx context.Context,
	device string,
	candidate Settings,
	openPort func(string, Settings) (device, error),
	timings probeTimings,
) (*Session, []byte, probeScore, error) {
	port, err := openPort(device, candidate)
	if err != nil {
		return nil, nil, probeNone, err
	}
	wake := make(chan struct{}, 1)
	session := newSession(port, device, func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})

	var buf []byte
	drainWake := func() {
		buf = session.Drain(buf)
	}

	passiveTimer := time.NewTimer(timings.passiveWait)
	defer passiveTimer.Stop()

passiveLoop:
	for {
		select {
		case <-ctx.Done():
			session.Close()
			<-session.Done()
			return nil, nil, probeNone, ctx.Err()
		case <-session.Done():
			if err := session.Err(); err != nil {
				return nil, nil, probeNone, err
			}
			break passiveLoop
		case <-wake:
			drainWake()
			if scoreProbeOutput(buf) == probeStrong {
				return session, buf, probeStrong, nil
			}
		case <-passiveTimer.C:
			drainWake()
			break passiveLoop
		}
	}

	if scoreProbeOutput(buf) == probeStrong {
		return session, buf, probeStrong, nil
	}

	session.Write([]byte{'\r'})
	activeTimer := time.NewTimer(timings.activeWait)
	defer activeTimer.Stop()
	var settleTimer *time.Timer
	var settleC <-chan time.Time
	defer func() {
		if settleTimer != nil {
			settleTimer.Stop()
		}
	}()

	for {
		select {
		case <-ctx.Done():
			session.Close()
			<-session.Done()
			return nil, nil, probeNone, ctx.Err()
		case <-session.Done():
			if err := session.Err(); err != nil {
				return nil, nil, probeNone, err
			}
			drainWake()
			return session, buf, scoreProbeOutput(buf), nil
		case <-wake:
			drainWake()
			score := scoreProbeOutput(buf)
			if score == probeStrong && settleTimer == nil {
				settleTimer = time.NewTimer(timings.settleWait)
				settleC = settleTimer.C
			}
		case <-settleC:
			drainWake()
			return session, buf, scoreProbeOutput(buf), nil
		case <-activeTimer.C:
			drainWake()
			return session, buf, scoreProbeOutput(buf), nil
		}
	}
}

// scoreProbeOutput judges whether bytes received during a baud probe look like
// readable console output rather than wrong-baud framing noise.
func scoreProbeOutput(data []byte) probeScore {
	if len(data) == 0 {
		return probeNone
	}
	printable, readable, bad := 0, 0, 0
	for len(data) > 0 {
		b := data[0]
		if b < utf8.RuneSelf {
			data = data[1:]
			switch {
			case b >= 0x20 && b <= 0x7e:
				printable++
				readable++
			case b == '\r' || b == '\n' || b == '\t' || b == '\b' || b == 0x1b || b == 0x07:
				readable++
			default:
				bad++
			}
			continue
		}
		r, size := utf8.DecodeRune(data)
		if r == utf8.RuneError && size == 1 {
			bad++
			data = data[1:]
			continue
		}
		data = data[size:]
		if unicode.IsPrint(r) {
			printable++
			readable++
		} else {
			bad++
		}
	}
	if bad == 0 {
		if printable >= 2 || (printable >= 1 && readable >= 2) {
			return probeStrong
		}
		if readable >= 2 {
			return probeWeak
		}
		return probeNone
	}
	total := readable + bad
	if printable >= 4 && bad*10 <= total {
		return probeStrong
	}
	return probeNone
}
