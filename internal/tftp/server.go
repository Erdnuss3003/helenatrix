package tftp

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	opRRQ   = 1
	opWRQ   = 2
	opDATA  = 3
	opACK   = 4
	opERROR = 5
	opOACK  = 6

	errUndefined       = 0
	errNotFound        = 1
	errAccessViolation = 2
	errDiskFull        = 3
	errIllegalOp       = 4
	errFileExists      = 6
	errOptionFailed    = 8

	defaultBlockSize = 512
	minBlockSize     = 8
	maxBlockSize     = 65464
	maxRequestSize   = 4096
	maxUploadSize    = 1 << 30

	DefaultTimeout      = 3 * time.Second
	DefaultRetries      = 5
	DefaultMaxTransfers = 20
)

type Config struct {
	Address        string
	Root           string
	UploadRoot     string
	UploadsEnabled bool
	Timeout        time.Duration
	Retries        int
	// MaxTransfers limits concurrent requests and protects the process from
	// unbounded goroutine and socket creation.
	MaxTransfers int
	// MaxTransferDuration limits the total lifetime of one download. Zero is unlimited.
	MaxTransferDuration time.Duration
	// Rate limits use payload bytes per second. Zero disables the limit.
	GlobalRateLimit     int64
	ConnectionRateLimit int64
	AccessDefault       string
	AccessRules         []AccessRule
	DownloadStorageID   string
	UploadStorageID     string
	AccessEvaluator     func(client, storage, protocol, operation string) bool
	StorageResolver     func(client, defaultStorage, name string, write bool) (path, storage string, err error)
	WritePolicy         func(storage, target string, size int64) bool
	WriteCommit         func(storage, target string, size int64, commit func() error) error
	Logger              *log.Logger
}

type Server struct {
	configMu           sync.RWMutex
	config             Config
	rootMu             sync.RWMutex
	root               string
	uploadRootMu       sync.RWMutex
	uploadRoot         string
	uploadTargetMu     sync.Mutex
	pendingWrites      sync.Map
	uploadTargets      map[string]struct{}
	limitMu            sync.Mutex
	activeSlots        int
	registry           *TransferRegistry
	stateMu            sync.RWMutex
	running            bool
	listenAddress      string
	listenerMu         sync.Mutex
	listener           *net.UDPConn
	listenerGeneration atomic.Uint64
	controlMu          sync.Mutex
	control            chan struct{}
	enabled            atomic.Bool
	globalLimiter      *bandwidthLimiter
	connectionRate     atomic.Int64
	accessMu           sync.RWMutex
	accessDefaultAllow bool
	accessRules        []compiledAccessRule
	networkBytes       atomic.Uint64
}

var errListenerRestart = errors.New("TFTP listener restart requested")

type RuntimeConfig struct {
	Address             string
	Timeout             time.Duration
	Retries             int
	MaxTransfers        int
	MaxTransferDuration time.Duration
	GlobalRateLimit     int64
	ConnectionRateLimit int64
	UploadsEnabled      bool
	AccessDefault       string
	AccessRules         []AccessRule
}

func NewServer(config Config) (*Server, error) {
	if config.Address == "" {
		config.Address = ":69"
	}
	if config.Root == "" {
		config.Root = "./storage"
	}
	if config.UploadRoot == "" {
		config.UploadRoot = "./uploads"
	}
	if config.Timeout <= 0 {
		config.Timeout = DefaultTimeout
	}
	if config.Retries < 1 {
		config.Retries = DefaultRetries
	}
	if config.MaxTransfers < 1 {
		config.MaxTransfers = DefaultMaxTransfers
	}
	if config.MaxTransferDuration < 0 {
		return nil, errors.New("maximum transfer duration cannot be negative")
	}
	if config.GlobalRateLimit < 0 || config.ConnectionRateLimit < 0 {
		return nil, errors.New("rate limits cannot be negative")
	}
	if config.Logger == nil {
		config.Logger = log.Default()
	}
	defaultAllow, accessRules, compiledRules, err := compileAccessPolicy(config.AccessDefault, config.AccessRules)
	if err != nil {
		return nil, fmt.Errorf("invalid access policy: %w", err)
	}
	config.AccessDefault = map[bool]string{true: "allow", false: "deny"}[defaultAllow]
	config.AccessRules = accessRules

	root, err := filepath.Abs(config.Root)
	if err != nil {
		return nil, fmt.Errorf("resolve storage root: %w", err)
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("create storage root: %w", err)
	}
	uploadRoot, err := filepath.Abs(config.UploadRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve upload root: %w", err)
	}
	if err := os.MkdirAll(uploadRoot, 0o750); err != nil {
		return nil, fmt.Errorf("create upload root: %w", err)
	}
	server := &Server{
		config:             config,
		root:               root,
		uploadRoot:         uploadRoot,
		uploadTargets:      make(map[string]struct{}),
		registry:           NewTransferRegistry(defaultHistoryLimit),
		control:            make(chan struct{}, 1),
		globalLimiter:      newBandwidthLimiter(config.GlobalRateLimit),
		accessDefaultAllow: defaultAllow,
		accessRules:        compiledRules,
	}
	server.enabled.Store(true)
	server.connectionRate.Store(config.ConnectionRateLimit)
	return server, nil
}

func (s *Server) Serve(ctx context.Context) error {
	for {
		if !s.enabled.Load() {
			select {
			case <-ctx.Done():
				return nil
			case <-s.control:
			}
			continue
		}
		err := s.serveListener(ctx)
		if err == nil || ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, errListenerRestart) {
			continue
		}
		return err
	}
}

func (s *Server) serveListener(ctx context.Context) error {
	config := s.currentConfig()
	address, err := net.ResolveUDPAddr("udp", config.Address)
	if err != nil {
		return fmt.Errorf("resolve address: %w", err)
	}
	listener, err := net.ListenUDP("udp", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", config.Address, err)
	}
	if !s.enabled.Load() {
		_ = listener.Close()
		return errListenerRestart
	}
	s.listenerMu.Lock()
	s.listener = listener
	s.listenerMu.Unlock()
	defer func() {
		s.listenerMu.Lock()
		if s.listener == listener {
			s.listener = nil
		}
		s.listenerMu.Unlock()
		_ = listener.Close()
	}()
	s.setRunning(true, listener.LocalAddr().String())
	s.listenerGeneration.Add(1)
	defer s.setRunning(false, "")

	config.Logger.Printf("listening on %s, root=%s, upload-root=%s, uploads-enabled=%t, max-transfers=%d", listener.LocalAddr(), s.Root(), s.UploadRoot(), config.UploadsEnabled, config.MaxTransfers)
	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()

	buffer := make([]byte, maxRequestSize)
	for {
		n, client, err := listener.ReadFromUDP(buffer)
		if err != nil {
			if ctx.Err() != nil {
				config.Logger.Print("stopped")
				return nil
			}
			if errors.Is(err, net.ErrClosed) {
				return errListenerRestart
			}
			config.Logger.Printf("receive request: %v", err)
			continue
		}
		request := append([]byte(nil), buffer[:n]...)
		// Retransmitted WRQs must not compete with their own active upload.
		// The existing transfer socket retransmits the initial ACK/OACK.
		var key string
		if len(request) >= 2 && binary.BigEndian.Uint16(request) == opWRQ {
			key = client.String() + "\x00" + string(request)
			if _, duplicate := s.pendingWrites.LoadOrStore(key, struct{}{}); duplicate {
				continue
			}
		}
		if s.tryAcquireSlot() {
			go func() {
				defer s.releaseSlot()
				if key != "" {
					defer s.pendingWrites.Delete(key)
				}
				s.handleRequest(client, request)
			}()
		} else {
			if key != "" {
				s.pendingWrites.Delete(key)
			}
			config.Logger.Printf("request rejected client=%s reason=transfer limit reached", client)
			s.sendListenerError(client, errUndefined, "server busy")
		}
	}
}

func (s *Server) handleRequest(client *net.UDPAddr, packet []byte) {
	config := s.currentConfig()
	request, err := parseRequest(packet)
	if err != nil {
		s.sendListenerError(client, errIllegalOp, "invalid request")
		return
	}
	direction := requestDirection(request.opcode)
	if direction == "" || request.mode != "octet" {
		s.sendListenerError(client, errIllegalOp, "only RRQ and WRQ in octet mode are supported")
		return
	}
	if config.StorageResolver == nil && !s.storageAllowed(client.IP, map[string]string{"download": config.DownloadStorageID, "upload": config.UploadStorageID}[direction], direction) {
		config.Logger.Printf("request rejected client=%s direction=%s reason=IP access policy", client, direction)
		s.sendListenerError(client, errAccessViolation, "access denied")
		return
	}
	if request.opcode == opWRQ {
		if !config.UploadsEnabled {
			s.sendListenerError(client, errAccessViolation, "uploads are disabled")
			return
		}
		s.handleWriteRequest(client, request, config)
		return
	}
	s.handleReadRequest(client, request, config)
}

func (s *Server) handleReadRequest(client *net.UDPAddr, request request, config Config) {
	path, storageID, err := "", config.DownloadStorageID, error(nil)
	if config.StorageResolver != nil {
		path, storageID, err = config.StorageResolver(client.IP.String(), config.DownloadStorageID, request.filename, false)
	} else {
		path, err = securePath(s.Root(), request.filename)
	}
	if err == nil && config.StorageResolver == nil && !s.storageAllowed(client.IP, storageID, "download") {
		err = errors.New("access policy denied")
	}
	if err != nil {
		config.Logger.Printf("denied client=%s file=%q reason=%v", client, request.filename, err)
		s.sendListenerError(client, errAccessViolation, "access denied")
		return
	}
	file, err := os.Open(path)
	if err != nil {
		config.Logger.Printf("open failed client=%s file=%q: %v", client, request.filename, err)
		s.sendListenerError(client, errNotFound, "file not found")
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		s.sendListenerError(client, errAccessViolation, "not a regular file")
		return
	}

	conn, err := net.DialUDP("udp", nil, client)
	if err != nil {
		config.Logger.Printf("connect client=%s: %v", client, err)
		return
	}
	defer conn.Close()

	transfer, err := negotiate(request.options, info.Size(), config.Timeout)
	if err != nil {
		_, _ = conn.Write(errorPacket(errOptionFailed, err.Error()))
		return
	}
	if len(transfer.options) > 0 {
		if err := s.sendAndWaitForACK(conn, 0, optionACKPacket(transfer.options), transfer.timeout, config.Retries, nil, time.Time{}); err != nil {
			config.Logger.Printf("option negotiation failed client=%s file=%q: %v", client, request.filename, err)
			return
		}
	}

	config.Logger.Printf("download started client=%s file=%q size=%d blocksize=%d", client, request.filename, info.Size(), transfer.blockSize)
	started := time.Now()
	transferID := s.registry.Start(client.String(), request.filename, info.Size())
	connectionLimiter := newBandwidthLimiter(s.connectionRate.Load())
	transferErr := s.sendFile(conn, file, transfer.blockSize, transfer.timeout, config.Retries, config.MaxTransferDuration, connectionLimiter, func(bytes int64) {
		s.registry.Progress(transferID, bytes)
	})
	s.registry.Finish(transferID, transferErr)
	if transferErr != nil {
		config.Logger.Printf("download failed client=%s file=%q: %v", client, request.filename, transferErr)
		return
	}
	config.Logger.Printf("download completed client=%s file=%q size=%d duration=%s", client, request.filename, info.Size(), time.Since(started).Round(time.Millisecond))
}

func (s *Server) sendFile(conn *net.UDPConn, reader io.Reader, blockSize int, timeout time.Duration, retries int, maxDuration time.Duration, connectionLimiter *bandwidthLimiter, progress func(int64)) error {
	data := make([]byte, blockSize)
	var transferred int64
	var deadline time.Time
	if maxDuration > 0 {
		deadline = time.Now().Add(maxDuration)
	}
	for block := uint16(1); ; block++ {
		if !deadline.IsZero() && time.Now().After(deadline) {
			return errors.New("maximum transfer duration exceeded")
		}
		n, err := io.ReadFull(reader, data)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
			return err
		}
		packet := dataPacket(block, data[:n])
		throttle := func() {
			connectionLimiter.setRate(s.connectionRate.Load())
			connectionLimiter.wait(n)
			s.globalLimiter.wait(n)
		}
		if err := s.sendAndWaitForACK(conn, block, packet, timeout, retries, throttle, deadline); err != nil {
			return err
		}
		transferred += int64(n)
		s.networkBytes.Add(uint64(n))
		if progress != nil {
			progress(transferred)
		}
		if n < blockSize {
			return nil
		}
	}
}

type Status struct {
	Running        bool   `json:"running"`
	Address        string `json:"address"`
	Root           string `json:"root"`
	UploadRoot     string `json:"uploadRoot"`
	ReadOnly       bool   `json:"readOnly"`
	UploadsEnabled bool   `json:"uploadsEnabled"`
	MaxTransfers   int    `json:"maxTransfers"`
}

func (s *Server) Status() Status {
	s.stateMu.RLock()
	running := s.running
	address := s.listenAddress
	s.stateMu.RUnlock()
	config := s.currentConfig()
	return Status{Running: running, Address: address, Root: s.Root(), UploadRoot: s.UploadRoot(), ReadOnly: !config.UploadsEnabled, UploadsEnabled: config.UploadsEnabled, MaxTransfers: config.MaxTransfers}
}

func (s *Server) RuntimeConfig() RuntimeConfig {
	config := s.currentConfig()
	return RuntimeConfig{
		Address: config.Address, Timeout: config.Timeout, Retries: config.Retries, MaxTransfers: config.MaxTransfers,
		MaxTransferDuration: config.MaxTransferDuration,
		GlobalRateLimit:     config.GlobalRateLimit, ConnectionRateLimit: config.ConnectionRateLimit,
		UploadsEnabled: config.UploadsEnabled,
		AccessDefault:  config.AccessDefault, AccessRules: cloneAccessRules(config.AccessRules),
	}
}

func (s *Server) ApplyRuntimeConfig(runtime RuntimeConfig) error {
	if runtime.Address == "" {
		return errors.New("listen address is required")
	}
	address, err := net.ResolveUDPAddr("udp", runtime.Address)
	if err != nil {
		return fmt.Errorf("invalid listen address: %w", err)
	}
	if runtime.Timeout < time.Second || runtime.Timeout > 255*time.Second {
		return errors.New("timeout must be between 1 and 255 seconds")
	}
	if runtime.Retries < 1 || runtime.Retries > 20 {
		return errors.New("retries must be between 1 and 20")
	}
	if runtime.MaxTransfers < 1 || runtime.MaxTransfers > 1000 {
		return errors.New("maximum transfers must be between 1 and 1000")
	}
	if runtime.MaxTransferDuration < 0 || runtime.MaxTransferDuration > 24*time.Hour {
		return errors.New("maximum transfer duration must be between 0 and 86400 seconds")
	}
	if runtime.GlobalRateLimit < 0 || runtime.ConnectionRateLimit < 0 {
		return errors.New("rate limits cannot be negative")
	}
	defaultAllow, accessRules, compiledRules, err := compileAccessPolicy(runtime.AccessDefault, runtime.AccessRules)
	if err != nil {
		return fmt.Errorf("invalid access policy: %w", err)
	}

	current := s.currentConfig()
	addressChanged := runtime.Address != current.Address
	if addressChanged {
		probe, probeErr := net.ListenUDP("udp", address)
		if probeErr != nil {
			return fmt.Errorf("cannot bind new listen address: %w", probeErr)
		}
		_ = probe.Close()
	}

	s.configMu.Lock()
	s.config.Address = runtime.Address
	s.config.Timeout = runtime.Timeout
	s.config.Retries = runtime.Retries
	s.config.MaxTransfers = runtime.MaxTransfers
	s.config.MaxTransferDuration = runtime.MaxTransferDuration
	s.config.GlobalRateLimit = runtime.GlobalRateLimit
	s.config.ConnectionRateLimit = runtime.ConnectionRateLimit
	s.config.UploadsEnabled = runtime.UploadsEnabled
	s.config.AccessDefault = map[bool]string{true: "allow", false: "deny"}[defaultAllow]
	s.config.AccessRules = accessRules
	s.configMu.Unlock()
	s.accessMu.Lock()
	s.accessDefaultAllow = defaultAllow
	s.accessRules = compiledRules
	s.accessMu.Unlock()
	s.globalLimiter.setRate(runtime.GlobalRateLimit)
	s.connectionRate.Store(runtime.ConnectionRateLimit)

	if addressChanged {
		s.listenerMu.Lock()
		listener := s.listener
		s.listenerMu.Unlock()
		if listener != nil {
			_ = listener.Close()
		}
	}
	return nil
}

func (s *Server) Restart() error {
	s.controlMu.Lock()
	defer s.controlMu.Unlock()
	if !s.enabled.Load() {
		return errors.New("TFTP listener is stopped")
	}
	return s.restartLocked()
}

func (s *Server) restartLocked() error {
	s.listenerMu.Lock()
	listener := s.listener
	generation := s.listenerGeneration.Load()
	s.listenerMu.Unlock()
	if listener == nil {
		return errors.New("TFTP listener is not running")
	}
	if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		return fmt.Errorf("close TFTP listener: %w", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		status := s.Status()
		if status.Running && s.listenerGeneration.Load() > generation {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return errors.New("TFTP listener did not restart in time")
}

// Stop closes the TFTP listener while leaving the REST API and active transfers
// available. The listener can be opened again with Start.
func (s *Server) Stop() error {
	s.controlMu.Lock()
	defer s.controlMu.Unlock()
	if !s.enabled.Swap(false) && !s.Status().Running {
		return nil
	}

	s.listenerMu.Lock()
	listener := s.listener
	s.listenerMu.Unlock()
	if listener != nil {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			return fmt.Errorf("close TFTP listener: %w", err)
		}
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !s.Status().Running {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return errors.New("TFTP listener did not stop in time")
}

// Start opens a previously stopped TFTP listener using the current runtime
// configuration.
func (s *Server) Start() error {
	s.controlMu.Lock()
	defer s.controlMu.Unlock()
	if s.enabled.Load() && s.Status().Running {
		return nil
	}

	generation := s.listenerGeneration.Load()
	s.enabled.Store(true)
	select {
	case s.control <- struct{}{}:
	default:
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if s.Status().Running && s.listenerGeneration.Load() > generation {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return errors.New("TFTP listener did not start in time")
}

func (s *Server) Transfers(activeOnly bool) []Transfer {
	return s.registry.Snapshot(activeOnly)
}

func (s *Server) TransferCounts() (active, completed, failed int) {
	return s.registry.Counts()
}

func (s *Server) ActiveRequests() int {
	s.limitMu.Lock()
	defer s.limitMu.Unlock()
	return s.activeSlots
}

func (s *Server) SubscribeTransfers() (<-chan TransferEvent, func()) {
	return s.registry.Subscribe()
}

func (s *Server) RecordExternalTransferStart(id, client, filename string, size int64, direction, protocol string, startedAt time.Time) {
	s.registry.StartWithID(id, client, filename, size, direction, protocol, startedAt)
}

func (s *Server) RecordExternalTransferFinish(id string, transferred int64, transferErr error) {
	s.registry.Progress(id, transferred)
	s.registry.Finish(id, transferErr)
}

func (s *Server) Root() string {
	s.rootMu.RLock()
	defer s.rootMu.RUnlock()
	return s.root
}

func (s *Server) UploadRoot() string {
	s.uploadRootMu.RLock()
	defer s.uploadRootMu.RUnlock()
	return s.uploadRoot
}

// SetRoot changes the directory used for new TFTP and web file operations.
// Callers must stop the listener and ensure that no transfers are active first.
func (s *Server) SetRoot(path string) error {
	if strings.ContainsRune(path, '\x00') {
		return errors.New("storage path contains an invalid character")
	}
	root, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return fmt.Errorf("resolve storage root: %w", err)
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return fmt.Errorf("create storage root: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("inspect storage root: %w", err)
	}
	if !info.IsDir() {
		return errors.New("storage path is not a directory")
	}
	s.rootMu.Lock()
	s.root = root
	s.rootMu.Unlock()
	s.configMu.Lock()
	s.config.Root = root
	s.configMu.Unlock()
	return nil
}

// SetUploadRoot changes the directory used for new TFTP write requests.
// Callers must stop the listener and ensure that no transfers are active first.
func (s *Server) SetUploadRoot(path string) error {
	if strings.ContainsRune(path, '\x00') {
		return errors.New("upload path contains an invalid character")
	}
	root, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return fmt.Errorf("resolve upload root: %w", err)
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return fmt.Errorf("create upload root: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("inspect upload root: %w", err)
	}
	if !info.IsDir() {
		return errors.New("upload path is not a directory")
	}
	s.uploadRootMu.Lock()
	s.uploadRoot = root
	s.uploadRootMu.Unlock()
	s.configMu.Lock()
	s.config.UploadRoot = root
	s.configMu.Unlock()
	return nil
}

func (s *Server) NetworkBytesSent() uint64 { return s.networkBytes.Load() }

func (s *Server) currentConfig() Config {
	s.configMu.RLock()
	defer s.configMu.RUnlock()
	config := s.config
	config.AccessRules = cloneAccessRules(s.config.AccessRules)
	return config
}

func (s *Server) clientAllowed(ip net.IP, direction string) bool {
	s.accessMu.RLock()
	defer s.accessMu.RUnlock()
	for _, rule := range s.accessRules {
		if (rule.direction == direction || rule.direction == "both") && rule.network.Contains(ip) {
			return rule.allow
		}
	}
	return s.accessDefaultAllow
}

func (s *Server) storageAllowed(ip net.IP, storageID, direction string) bool {
	config := s.currentConfig()
	if config.AccessEvaluator != nil && !config.AccessEvaluator(ip.String(), storageID, "tftp", direction) {
		return false
	}
	return s.clientAllowed(ip, direction)
}

func (s *Server) tryAcquireSlot() bool {
	limit := s.currentConfig().MaxTransfers
	s.limitMu.Lock()
	defer s.limitMu.Unlock()
	if s.activeSlots >= limit {
		return false
	}
	s.activeSlots++
	return true
}

func (s *Server) releaseSlot() {
	s.limitMu.Lock()
	if s.activeSlots > 0 {
		s.activeSlots--
	}
	s.limitMu.Unlock()
}

func (s *Server) setRunning(running bool, address string) {
	s.stateMu.Lock()
	s.running = running
	s.listenAddress = address
	s.stateMu.Unlock()
}

func (s *Server) sendAndWaitForACK(conn *net.UDPConn, block uint16, packet []byte, timeout time.Duration, retries int, throttle func(), transferDeadline time.Time) error {
	ack := make([]byte, 516)
	for attempt := 1; attempt <= retries; attempt++ {
		if throttle != nil {
			throttle()
		}
		attemptTimeout := timeout
		if !transferDeadline.IsZero() {
			remaining := time.Until(transferDeadline)
			if remaining <= 0 {
				return errors.New("maximum transfer duration exceeded")
			}
			if remaining < attemptTimeout {
				attemptTimeout = remaining
			}
		}
		if err := conn.SetDeadline(time.Now().Add(attemptTimeout)); err != nil {
			return err
		}
		if _, err := conn.Write(packet); err != nil {
			return err
		}
		n, err := conn.Read(ack)
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				if !transferDeadline.IsZero() && time.Now().After(transferDeadline) {
					return errors.New("maximum transfer duration exceeded")
				}
				continue
			}
			return err
		}
		if n == 4 && binary.BigEndian.Uint16(ack[:2]) == opACK && binary.BigEndian.Uint16(ack[2:4]) == block {
			return nil
		}
		if n >= 2 && binary.BigEndian.Uint16(ack[:2]) == opERROR {
			return errors.New("client reported a TFTP error")
		}
	}
	return fmt.Errorf("timeout waiting for ACK block %d", block)
}

func (s *Server) sendListenerError(client *net.UDPAddr, code uint16, message string) {
	conn, err := net.DialUDP("udp", nil, client)
	if err != nil {
		return
	}
	defer conn.Close()
	_, _ = conn.Write(errorPacket(code, message))
}

type request struct {
	opcode   uint16
	filename string
	mode     string
	options  map[string]string
}

func packetDirection(packet []byte) string {
	if len(packet) < 2 {
		return ""
	}
	return requestDirection(binary.BigEndian.Uint16(packet[:2]))
}

func requestDirection(opcode uint16) string {
	switch opcode {
	case opRRQ:
		return "download"
	case opWRQ:
		return "upload"
	default:
		return ""
	}
}

func parseRequest(packet []byte) (request, error) {
	if len(packet) < 4 {
		return request{}, errors.New("packet too short")
	}
	if packet[len(packet)-1] != 0 {
		return request{}, errors.New("request is not null terminated")
	}
	parts := strings.Split(string(packet[2:len(packet)-1]), "\x00")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" || (len(parts)-2)%2 != 0 {
		return request{}, errors.New("missing filename, mode, or option value")
	}
	result := request{
		opcode:   binary.BigEndian.Uint16(packet[:2]),
		filename: parts[0],
		mode:     strings.ToLower(parts[1]),
		options:  make(map[string]string),
	}
	for i := 2; i < len(parts); i += 2 {
		name := strings.ToLower(parts[i])
		if name == "" || parts[i+1] == "" {
			return request{}, errors.New("empty option name or value")
		}
		result.options[name] = parts[i+1]
	}
	return result, nil
}

type transferOptions struct {
	blockSize int
	timeout   time.Duration
	options   map[string]string
}

func negotiate(options map[string]string, fileSize int64, defaultTimeout time.Duration) (transferOptions, error) {
	result := transferOptions{blockSize: defaultBlockSize, timeout: defaultTimeout, options: make(map[string]string)}
	if value, ok := options["blksize"]; ok {
		blockSize, err := parseDecimal(value)
		if err != nil || blockSize < minBlockSize || blockSize > maxBlockSize {
			return transferOptions{}, errors.New("invalid blksize option")
		}
		result.blockSize = blockSize
		result.options["blksize"] = fmt.Sprint(blockSize)
	}
	if value, ok := options["timeout"]; ok {
		seconds, err := parseDecimal(value)
		if err != nil || seconds < 1 || seconds > 255 {
			return transferOptions{}, errors.New("invalid timeout option")
		}
		result.timeout = time.Duration(seconds) * time.Second
		result.options["timeout"] = fmt.Sprint(seconds)
	}
	if value, ok := options["tsize"]; ok {
		if value != "0" {
			return transferOptions{}, errors.New("RRQ tsize must be zero")
		}
		// Some clients reject a zero tsize in OACK. Decline this optional
		// negotiation for empty files and send the terminating DATA packet.
		if fileSize > 0 {
			result.options["tsize"] = fmt.Sprint(fileSize)
		}
	}
	return result, nil
}

func parseDecimal(value string) (int, error) {
	if value == "" {
		return 0, errors.New("empty number")
	}
	n := 0
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return 0, errors.New("not a decimal number")
		}
		nextDigit := int(digit - '0')
		if n > (maxBlockSize-nextDigit)/10 {
			return 0, errors.New("number too large")
		}
		n = n*10 + nextDigit
	}
	return n, nil
}

func securePath(root, requested string) (string, error) {
	if requested == "" || strings.ContainsRune(requested, '\x00') || filepath.IsAbs(requested) {
		return "", errors.New("invalid path")
	}
	requested = filepath.FromSlash(strings.ReplaceAll(requested, "\\", "/"))
	candidate := filepath.Clean(filepath.Join(root, requested))
	relative, err := filepath.Rel(root, candidate)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("path leaves storage root")
	}

	current := root
	for _, component := range strings.Split(relative, string(filepath.Separator)) {
		if component == "." || component == "" {
			continue
		}
		current = filepath.Join(current, component)
		info, statErr := os.Lstat(current)
		if statErr != nil {
			if os.IsNotExist(statErr) {
				break
			}
			return "", statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("symbolic links are not allowed")
		}
	}
	return candidate, nil
}

func dataPacket(block uint16, data []byte) []byte {
	packet := make([]byte, 4+len(data))
	binary.BigEndian.PutUint16(packet[:2], opDATA)
	binary.BigEndian.PutUint16(packet[2:4], block)
	copy(packet[4:], data)
	return packet
}

func errorPacket(code uint16, message string) []byte {
	packet := make([]byte, 4+len(message)+1)
	binary.BigEndian.PutUint16(packet[:2], opERROR)
	binary.BigEndian.PutUint16(packet[2:4], code)
	copy(packet[4:], message)
	return packet
}

func optionACKPacket(options map[string]string) []byte {
	packet := []byte{0, opOACK}
	for _, name := range []string{"blksize", "timeout", "tsize"} {
		value, ok := options[name]
		if !ok {
			continue
		}
		packet = append(packet, name...)
		packet = append(packet, 0)
		packet = append(packet, value...)
		packet = append(packet, 0)
	}
	return packet
}
