// Package tftpfile serves one local directory over UDP TFTP (RFC 1350 plus
// RFC 2347/2348/2349 option negotiation for blksize, timeout, and tsize) for
// switch and router firmware upgrades and configuration backups.
package tftpfile

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultPort is the standard IANA TFTP UDP port.
	DefaultPort uint16 = 69

	defaultBlockSize = 512
	minBlockSize     = 8
	maxBlockSize     = 65464
	defaultTimeout   = 2 * time.Second
	maxRetries       = 5
	maxPacketBytes   = 65535
)

const (
	opRRQ   uint16 = 1
	opWRQ   uint16 = 2
	opDATA  uint16 = 3
	opACK   uint16 = 4
	opERROR uint16 = 5
	opOACK  uint16 = 6
)

const (
	errUndefined       uint16 = 0
	errNotFound        uint16 = 1
	errAccessViolation uint16 = 2
	errDiskFull        uint16 = 3
	errIllegalOp       uint16 = 4
	errFileExists      uint16 = 6
)

// Errors a caller can inspect with errors.Is.
var (
	ErrNotDirectory = errors.New("tftpfile: the shared folder is not a directory")
	ErrBadPort      = errors.New("tftpfile: the port must be between 1 and 65535")
	ErrRunning      = errors.New("tftpfile: the server is already running")
	ErrNotRunning   = errors.New("tftpfile: the server is not running")
	errEscapes      = errors.New("tftpfile: the path leaves the shared folder")
)

// Config defines what directory is shared and whether devices may upload.
type Config struct {
	Root        string
	Port        uint16
	Host        string
	AllowUpload bool
	// TransferTimeout overrides the per-packet wait timeout when positive (mainly for tests).
	TransferTimeout time.Duration
	// fork: OnEvent receives completed TFTP transfer events when set.
	OnEvent func(Event)
}

// fork: Event describes one completed TFTP transfer for live logs.
type Event struct {
	Time   time.Time
	Client string
	Op     string
	Path   string
	Bytes  int64
	Err    string
}

// Validate checks that the configuration can start a listener.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Root) == "" {
		return ErrNotDirectory
	}
	info, err := os.Stat(c.Root)
	if err != nil || !info.IsDir() {
		return ErrNotDirectory
	}
	if c.Port < 1 {
		return ErrBadPort
	}
	return nil
}

// Snapshot is a thread-safe point-in-time view of server status and counters.
type Snapshot struct {
	Running    bool
	Port       uint16
	Root       string
	Addresses  []string
	Requests   uint64
	Uploaded   uint64
	Downloaded uint64
	Active     int32
	StartedAt  time.Time
	LastFile   string
	Err        error
}

// Server serves one local folder over UDP TFTP.
type Server struct {
	mu        sync.Mutex
	config    Config
	rootReal  string
	conn      net.PacketConn
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	running   bool
	started   time.Time
	addresses []string
	lastFile  string
	err       error

	requests   atomic.Uint64
	uploaded   atomic.Uint64
	downloaded atomic.Uint64
	active     atomic.Int32
}

// New validates config and returns a stopped TFTP server.
func New(config Config) (*Server, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	root := filepath.Clean(config.Root)
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		rootReal = root
	}
	return &Server{config: config, rootReal: rootReal}, nil
}

// Config returns a copy of the server configuration.
func (s *Server) Config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.config
}

// SetAllowUpload updates the WRQ permission live without restarting.
func (s *Server) SetAllowUpload(allow bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config.AllowUpload = allow
}

func (s *Server) allowUpload() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.config.AllowUpload
}

// Running reports whether the UDP listener is active.
func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Start binds the configured UDP port and starts serving RRQ/WRQ requests.
func (s *Server) Start() error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return ErrRunning
	}
	port := s.config.Port
	host := s.config.Host
	s.mu.Unlock()

	addrs := runAddresses(host, port)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return ErrRunning
	}
	conn, err := net.ListenPacket("udp", net.JoinHostPort(host, strconv.Itoa(int(port))))
	if err != nil {
		s.err = err
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.conn = conn
	s.cancel = cancel
	s.running = true
	s.started = time.Now()
	s.addresses = addrs
	s.err = nil
	s.lastFile = ""
	s.requests.Store(0)
	s.uploaded.Store(0)
	s.downloaded.Store(0)
	s.active.Store(0)

	s.wg.Add(1)
	go s.serve(ctx, conn)
	return nil
}

// Stop closes the UDP socket, cancels in-flight transfers, and waits briefly for cleanup.
func (s *Server) Stop() error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return ErrNotRunning
	}
	conn := s.conn
	cancel := s.cancel
	s.running = false
	s.conn = nil
	s.cancel = nil
	s.addresses = nil
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if conn != nil {
		_ = conn.Close()
	}

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
	return nil
}

// RefreshAddresses refreshes the cached interface address list while running.
func (s *Server) RefreshAddresses() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	port := s.config.Port
	host := s.config.Host
	s.mu.Unlock()

	addrs := runAddresses(host, port)
	s.mu.Lock()
	if s.running {
		s.addresses = addrs
	}
	s.mu.Unlock()
}

// Snapshot returns current server state and transfer counters.
func (s *Server) Snapshot() Snapshot {
	s.mu.Lock()
	cfg, running, started, err, last := s.config, s.running, s.started, s.err, s.lastFile
	addrs := append([]string(nil), s.addresses...)
	s.mu.Unlock()

	snap := Snapshot{
		Running:    running,
		Port:       cfg.Port,
		Root:       cfg.Root,
		Requests:   s.requests.Load(),
		Uploaded:   s.uploaded.Load(),
		Downloaded: s.downloaded.Load(),
		Active:     s.active.Load(),
		StartedAt:  started,
		LastFile:   last,
		Err:        err,
	}
	if running {
		snap.Addresses = addrs
	}
	return snap
}

func (s *Server) recordLastFile(name string) {
	s.mu.Lock()
	s.lastFile = name
	s.mu.Unlock()
}

// fork: emit sends a completed TFTP transfer event to Config.OnEvent when set.
func (s *Server) emit(peer net.Addr, op, name string, bytes int64, errText string) {
	s.mu.Lock()
	fn := s.config.OnEvent
	s.mu.Unlock()
	if fn == nil {
		return
	}
	client := ""
	if peer != nil {
		client = peer.String()
		if host, _, err := net.SplitHostPort(client); err == nil {
			client = host
		}
	}
	fn(Event{Time: time.Now(), Client: client, Op: op, Path: name, Bytes: bytes, Err: errText})
}

func (s *Server) serve(ctx context.Context, conn net.PacketConn) {
	defer s.wg.Done()
	buf := make([]byte, maxPacketBytes)
	for {
		n, peer, err := conn.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if n < 2 {
			continue
		}
		pkt := make([]byte, n)
		copy(pkt, buf[:n])
		s.dispatch(ctx, conn, peer, pkt)
	}
}

func (s *Server) dispatch(ctx context.Context, listener net.PacketConn, peer net.Addr, pkt []byte) {
	opcode := binary.BigEndian.Uint16(pkt[:2])
	if opcode != opRRQ && opcode != opWRQ {
		_, _ = listener.WriteTo(encodeError(errIllegalOp, "expected RRQ or WRQ"), peer)
		return
	}
	filename, mode, opts, ok := parseRequest(pkt[2:])
	if !ok {
		_, _ = listener.WriteTo(encodeError(errIllegalOp, "malformed TFTP request"), peer)
		return
	}
	lowerMode := strings.ToLower(mode)
	if lowerMode != "octet" && lowerMode != "netascii" {
		_, _ = listener.WriteTo(encodeError(errIllegalOp, "unsupported transfer mode"), peer)
		return
	}
	target, err := s.resolve(filename)
	if err != nil {
		_, _ = listener.WriteTo(encodeError(errAccessViolation, "access denied"), peer)
		return
	}

	s.requests.Add(1)
	s.active.Add(1)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.active.Add(-1)
		s.handleTransfer(ctx, opcode, filename, target, opts, peer)
	}()
}

type transferOptions struct {
	blksize    int
	hasBlksize bool
	timeout    time.Duration
	hasTimeout bool
	tsize      int64
	hasTsize   bool
}

func parseRequest(payload []byte) (filename, mode string, opts map[string]string, ok bool) {
	fields := make([]string, 0, 6)
	start := 0
	for i := 0; i < len(payload); i++ {
		if payload[i] == 0 {
			fields = append(fields, string(payload[start:i]))
			start = i + 1
		}
	}
	if len(fields) < 2 || fields[0] == "" || fields[1] == "" {
		return "", "", nil, false
	}
	opts = make(map[string]string)
	for i := 2; i+1 < len(fields); i += 2 {
		opts[strings.ToLower(fields[i])] = fields[i+1]
	}
	return fields[0], fields[1], opts, true
}

func negotiateOptions(raw map[string]string, baseTimeout time.Duration) (transferOptions, []string) {
	out := transferOptions{
		blksize: defaultBlockSize,
		timeout: baseTimeout,
	}
	var ackPairs []string
	if v, ok := raw["blksize"]; ok {
		if n, err := strconv.Atoi(v); err == nil {
			if n < minBlockSize {
				n = minBlockSize
			} else if n > maxBlockSize {
				n = maxBlockSize
			}
			out.blksize = n
			out.hasBlksize = true
			ackPairs = append(ackPairs, "blksize", strconv.Itoa(n))
		}
	}
	if v, ok := raw["timeout"]; ok {
		if sec, err := strconv.Atoi(v); err == nil && sec >= 1 && sec <= 60 {
			out.timeout = time.Duration(sec) * time.Second
			out.hasTimeout = true
			ackPairs = append(ackPairs, "timeout", strconv.Itoa(sec))
		}
	}
	if v, ok := raw["tsize"]; ok {
		if sz, err := strconv.ParseInt(v, 10, 64); err == nil && sz >= 0 {
			out.tsize = sz
			out.hasTsize = true
		}
	}
	return out, ackPairs
}

func (s *Server) handleTransfer(ctx context.Context, opcode uint16, reqName, target string, rawOpts map[string]string, peer net.Addr) {
	baseTimeout := s.Config().TransferTimeout
	if baseTimeout <= 0 {
		baseTimeout = defaultTimeout
	}
	host := s.Config().Host
	transferConn, err := net.ListenPacket("udp", net.JoinHostPort(host, "0"))
	if err != nil {
		return
	}
	defer transferConn.Close()

	stopWatch := context.AfterFunc(ctx, func() {
		_ = transferConn.Close()
	})
	defer stopWatch()

	opts, ackPairs := negotiateOptions(rawOpts, baseTimeout)
	if opcode == opRRQ {
		s.serveRead(ctx, transferConn, peer, reqName, target, opts, ackPairs)
		return
	}
	s.serveWrite(ctx, transferConn, peer, reqName, target, opts, ackPairs)
}

func (s *Server) serveRead(ctx context.Context, conn net.PacketConn, peer net.Addr, reqName, target string, opts transferOptions, ackPairs []string) {
	file, err := os.Open(target)
	if err != nil {
		code := errNotFound
		if errors.Is(err, os.ErrPermission) {
			code = errAccessViolation
		}
		_, _ = conn.WriteTo(encodeError(code, "cannot open file"), peer)
		s.emit(peer, "RRQ", reqName, 0, "file not found")
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || info.IsDir() {
		_, _ = conn.WriteTo(encodeError(errNotFound, "not a regular file"), peer)
		s.emit(peer, "RRQ", reqName, 0, "not a regular file")
		return
	}

	if opts.hasTsize {
		ackPairs = append(ackPairs, "tsize", strconv.FormatInt(info.Size(), 10))
	}

	recvBuf := make([]byte, maxPacketBytes)
	if len(ackPairs) > 0 {
		oack := encodeOACK(ackPairs)
		if !sendAndWaitACK(ctx, conn, peer, oack, 0, opts.timeout, recvBuf) {
			s.emit(peer, "RRQ", reqName, 0, "oack timeout")
			return
		}
	}

	blockBuf := make([]byte, 4+opts.blksize)
	var block uint16 = 1
	var total int64
	for {
		n, readErr := io.ReadFull(file, blockBuf[4:])
		if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
			_, _ = conn.WriteTo(encodeError(errUndefined, "read error"), peer)
			s.emit(peer, "RRQ", reqName, total, "read error")
			return
		}
		binary.BigEndian.PutUint16(blockBuf[0:2], opDATA)
		binary.BigEndian.PutUint16(blockBuf[2:4], block)
		pkt := blockBuf[:4+n]

		if !sendAndWaitACK(ctx, conn, peer, pkt, block, opts.timeout, recvBuf) {
			s.emit(peer, "RRQ", reqName, total, "transfer timeout")
			return
		}
		s.downloaded.Add(uint64(n))
		total += int64(n)
		if n < opts.blksize {
			s.recordLastFile(filepath.Base(target))
			s.emit(peer, "RRQ", reqName, total, "")
			return
		}
		block++
	}
}

func (s *Server) serveWrite(ctx context.Context, conn net.PacketConn, peer net.Addr, reqName, target string, opts transferOptions, ackPairs []string) {
	if !s.allowUpload() {
		_, _ = conn.WriteTo(encodeError(errAccessViolation, "uploads disabled"), peer)
		s.emit(peer, "WRQ", reqName, 0, "uploads disabled")
		return
	}
	if opts.hasTsize {
		ackPairs = append(ackPairs, "tsize", strconv.FormatInt(opts.tsize, 10))
	}

	parent := filepath.Dir(target)
	if _, err := os.Stat(parent); err != nil {
		_, _ = conn.WriteTo(encodeError(errNotFound, "destination directory missing"), peer)
		return
	}

	tmp, err := os.CreateTemp(parent, ".motty-tftp-*")
	if err != nil {
		_, _ = conn.WriteTo(encodeError(errAccessViolation, "cannot create destination file"), peer)
		return
	}
	tmpPath := tmp.Name()
	committed := false
	defer func() {
		_ = tmp.Close()
		if !committed {
			_ = os.Remove(tmpPath)
		}
	}()

	initialPkt := encodeACK(0)
	if len(ackPairs) > 0 {
		initialPkt = encodeOACK(ackPairs)
	}

	lastACK := initialPkt
	var expectedBlock uint16 = 1
	var total int64
	recvBuf := make([]byte, maxPacketBytes)

	for {
		pkt, from, ok := exchangeDataPacket(ctx, conn, peer, lastACK, expectedBlock, opts.timeout, recvBuf)
		if !ok {
			s.emit(peer, "WRQ", reqName, total, "transfer timeout")
			return
		}
		peer = from
		data := pkt[4:]
		if len(data) > 0 {
			if _, err := tmp.Write(data); err != nil {
				_, _ = conn.WriteTo(encodeError(errDiskFull, "write failed"), peer)
				s.emit(peer, "WRQ", reqName, total, "write failed")
				return
			}
			s.uploaded.Add(uint64(len(data)))
			total += int64(len(data))
		}
		ack := encodeACK(expectedBlock)
		if len(data) < opts.blksize {
			if err := tmp.Close(); err != nil {
				_, _ = conn.WriteTo(encodeError(errDiskFull, "close failed"), peer)
				s.emit(peer, "WRQ", reqName, total, "close failed")
				return
			}
			if err := os.Rename(tmpPath, target); err != nil {
				// Overwrite existing file cleanly on platforms where Rename rejects existing files,
				// though os.Rename replaces files on POSIX/modern Windows.
				_ = os.Remove(target)
				if err := os.Rename(tmpPath, target); err != nil {
					_, _ = conn.WriteTo(encodeError(errFileExists, "cannot save file"), peer)
					s.emit(peer, "WRQ", reqName, total, "cannot save file")
					return
				}
			}
			committed = true
			s.recordLastFile(filepath.Base(reqName))
			// Send final ACK only after the uploaded file is closed and committed to disk.
			_, _ = conn.WriteTo(ack, peer)
			s.emit(peer, "WRQ", reqName, total, "")
			return
		}
		lastACK = ack
		expectedBlock++
	}
}

func sendAndWaitACK(ctx context.Context, conn net.PacketConn, peer net.Addr, pkt []byte, wantBlock uint16, timeout time.Duration, recvBuf []byte) bool {
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if ctx.Err() != nil {
			return false
		}
		if _, err := conn.WriteTo(pkt, peer); err != nil {
			return false
		}
		deadline := time.Now().Add(timeout)
		for {
			_ = conn.SetReadDeadline(deadline)
			n, from, err := conn.ReadFrom(recvBuf)
			if err != nil {
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					break
				}
				return false
			}
			if !samePeerHost(peer, from) || n < 2 {
				continue
			}
			op := binary.BigEndian.Uint16(recvBuf[:2])
			if op == opERROR {
				return false
			}
			if op == opACK && n >= 4 {
				block := binary.BigEndian.Uint16(recvBuf[2:4])
				if block == wantBlock {
					return true
				}
			}
		}
	}
	return false
}

func exchangeDataPacket(ctx context.Context, conn net.PacketConn, peer net.Addr, sendPkt []byte, wantBlock uint16, timeout time.Duration, recvBuf []byte) ([]byte, net.Addr, bool) {
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if ctx.Err() != nil {
			return nil, nil, false
		}
		if _, err := conn.WriteTo(sendPkt, peer); err != nil {
			return nil, nil, false
		}
		deadline := time.Now().Add(timeout)
		for {
			_ = conn.SetReadDeadline(deadline)
			n, from, err := conn.ReadFrom(recvBuf)
			if err != nil {
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					break
				}
				return nil, nil, false
			}
			if !samePeerHost(peer, from) || n < 4 {
				continue
			}
			op := binary.BigEndian.Uint16(recvBuf[:2])
			if op == opERROR {
				return nil, nil, false
			}
			if op == opDATA {
				block := binary.BigEndian.Uint16(recvBuf[2:4])
				if block == wantBlock {
					out := make([]byte, n)
					copy(out, recvBuf[:n])
					return out, from, true
				}
				if block == wantBlock-1 {
					// Peer missed our previous ACK; resend it once without counting against timeout retries.
					_, _ = conn.WriteTo(sendPkt, from)
				}
			}
		}
	}
	return nil, nil, false
}

func samePeerHost(expected, actual net.Addr) bool {
	eu, ok1 := expected.(*net.UDPAddr)
	au, ok2 := actual.(*net.UDPAddr)
	if !ok1 || !ok2 {
		return expected.String() == actual.String()
	}
	return eu.Port == au.Port && eu.IP.Equal(au.IP)
}

func encodeACK(block uint16) []byte {
	pkt := make([]byte, 4)
	binary.BigEndian.PutUint16(pkt[0:2], opACK)
	binary.BigEndian.PutUint16(pkt[2:4], block)
	return pkt
}

func encodeOACK(pairs []string) []byte {
	size := 2
	for _, s := range pairs {
		size += len(s) + 1
	}
	pkt := make([]byte, 0, size)
	pkt = binary.BigEndian.AppendUint16(pkt, opOACK)
	for _, s := range pairs {
		pkt = append(pkt, s...)
		pkt = append(pkt, 0)
	}
	return pkt
}

func encodeError(code uint16, msg string) []byte {
	pkt := make([]byte, 0, 5+len(msg))
	pkt = binary.BigEndian.AppendUint16(pkt, opERROR)
	pkt = binary.BigEndian.AppendUint16(pkt, code)
	pkt = append(pkt, msg...)
	pkt = append(pkt, 0)
	return pkt
}

// resolve cleans reqPath and enforces strict containment under rootReal,
// blocking both lexical ".." traversal and symlink escapes.
func (s *Server) resolve(reqPath string) (string, error) {
	cleaned := filepath.Clean("/" + filepath.FromSlash(strings.ReplaceAll(reqPath, "\\", "/")))
	if cleaned == string(filepath.Separator) || cleaned == "." {
		return "", errEscapes
	}
	full := filepath.Join(s.rootReal, cleaned)
	rooted := s.rootReal + string(filepath.Separator)
	if full != s.rootReal && !strings.HasPrefix(full, rooted) {
		return "", errEscapes
	}
	for probe := full; ; {
		resolved, err := filepath.EvalSymlinks(probe)
		if err == nil {
			if resolved != s.rootReal && !strings.HasPrefix(resolved, rooted) {
				return "", errEscapes
			}
			return full, nil
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return full, nil
		}
		probe = parent
	}
}

func runAddresses(host string, port uint16) []string {
	if host != "" {
		return []string{net.JoinHostPort(host, strconv.Itoa(int(port)))}
	}
	return Addresses(port)
}

// Addresses returns every host:port UDP endpoint this machine exposes.
func Addresses(port uint16) []string {
	addrs := []string{fmt.Sprintf("127.0.0.1:%d", port)}
	interfaces, err := net.Interfaces()
	if err != nil {
		return addrs
	}
	var six []string
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		ifAddrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range ifAddrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			if ip.To4() != nil {
				addrs = append(addrs, fmt.Sprintf("%s:%d", ip.String(), port))
				continue
			}
			if ip.IsLinkLocalUnicast() {
				continue
			}
			six = append(six, fmt.Sprintf("[%s]:%d", ip.String(), port))
		}
	}
	return append(addrs, six...)
}
