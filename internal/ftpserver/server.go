package ftpserver

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

type Status struct {
	Enabled           bool   `json:"enabled"`
	Running           bool   `json:"running"`
	Address           string `json:"address"`
	TLSMode           string `json:"tlsMode"`
	ActiveConnections int64  `json:"activeConnections"`
	BytesSent         uint64 `json:"bytesSent"`
	BytesReceived     uint64 `json:"bytesReceived"`
}
type TransferEvent struct {
	ID, Type, Username, RemoteAddress, Direction, Path string
	Bytes                                              int64
	StartedAt, CompletedAt                             time.Time
	Error                                              string
}

type Server struct {
	config          Config
	users           *UserStore
	logger          *log.Logger
	tlsConfig       *tls.Config
	onTransfer      func(TransferEvent)
	accessEvaluator func(client, storage, protocol, operation string) bool
	writePolicy     func(storage, target string, size int64) bool
	writeCommit     func(storage, target string, size int64, commit func() error) error
	mu              sync.RWMutex
	listener        net.Listener
	sessions        map[*session]struct{}
	running         bool
	active          atomic.Int64
	passiveCursor   atomic.Uint32
	sent            atomic.Uint64
	received        atomic.Uint64
	authMu          sync.Mutex
	authState       map[string]loginAttempt
}

type loginAttempt struct {
	Count                       int
	WindowStarted, BlockedUntil time.Time
}

func New(config Config, users *UserStore, logger *log.Logger) (*Server, error) {
	c, err := config.Normalize()
	if err != nil {
		return nil, err
	}
	if users == nil {
		return nil, errors.New("FTP user store is required")
	}
	if logger == nil {
		logger = log.Default()
	}
	var tlsConfig *tls.Config
	if c.Enabled && c.TLSMode != TLSDisabled {
		certificate, err := tls.LoadX509KeyPair(c.CertificatePath, c.PrivateKeyPath)
		if err != nil {
			return nil, fmt.Errorf("load FTP TLS certificate: %w", err)
		}
		tlsConfig = &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
	}
	return &Server{config: c, users: users, logger: logger, tlsConfig: tlsConfig, sessions: map[*session]struct{}{}, authState: map[string]loginAttempt{}}, nil
}
func (s *Server) SetTransferHandler(handler func(TransferEvent)) {
	s.mu.Lock()
	s.onTransfer = handler
	s.mu.Unlock()
}
func (s *Server) SetAccessEvaluator(evaluator func(client, storage, protocol, operation string) bool) {
	s.mu.Lock()
	s.accessEvaluator = evaluator
	s.mu.Unlock()
}
func (s *Server) SetWritePolicy(policy func(storage, target string, size int64) bool) {
	s.mu.Lock()
	s.writePolicy = policy
	s.mu.Unlock()
}
func (s *Server) SetWriteCommit(commit func(storage, target string, size int64, publish func() error) error) {
	s.mu.Lock()
	s.writeCommit = commit
	s.mu.Unlock()
}
func (s *Server) Config() Config { s.mu.RLock(); defer s.mu.RUnlock(); return s.config }
func (s *Server) TLSConfig() *tls.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.tlsConfig == nil {
		return nil
	}
	return s.tlsConfig.Clone()
}
func (s *Server) Status() Status {
	s.mu.RLock()
	running := s.running
	config := s.config
	s.mu.RUnlock()
	return Status{Enabled: config.Enabled, Running: running, Address: config.Address(), TLSMode: config.TLSMode, ActiveConnections: s.active.Load(), BytesSent: s.sent.Load(), BytesReceived: s.received.Load()}
}

func (s *Server) Serve(ctx context.Context) error {
	if s.config.Enabled {
		if err := s.Start(); err != nil {
			return err
		}
	}
	<-ctx.Done()
	return s.Stop()
}
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return errors.New("FTP listener is already running")
	}
	if s.config.TLSMode != TLSDisabled && s.tlsConfig == nil {
		return errors.New("FTP TLS certificate is not configured")
	}
	ln, err := net.Listen("tcp", s.config.Address())
	if err != nil {
		return fmt.Errorf("listen for FTP on %s: %w", s.config.Address(), err)
	}
	s.listener = ln
	s.running = true
	s.logger.Printf("FTP/FTPS listening on %s", ln.Addr())
	go s.acceptLoop(ln)
	return nil
}
func (s *Server) acceptLoop(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			s.mu.RLock()
			running := s.running && s.listener == ln
			s.mu.RUnlock()
			if !running {
				return
			}
			if temporary, ok := err.(net.Error); ok && temporary.Temporary() {
				continue
			}
			s.logger.Printf("FTP accept failed: %v", err)
			return
		}
		if s.active.Load() >= int64(s.Config().MaxConnections) {
			_, _ = io.WriteString(conn, "421 Too many connections\r\n")
			_ = conn.Close()
			continue
		}
		client := newSession(s, conn)
		s.mu.Lock()
		s.sessions[client] = struct{}{}
		s.mu.Unlock()
		s.active.Add(1)
		go client.serve()
	}
}
func (s *Server) Stop() error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	s.running = false
	ln := s.listener
	s.listener = nil
	sessions := make([]*session, 0, len(s.sessions))
	for client := range s.sessions {
		sessions = append(sessions, client)
	}
	s.mu.Unlock()
	var err error
	if ln != nil {
		err = ln.Close()
	}
	for _, client := range sessions {
		client.close()
	}
	return err
}

func (s *Server) ApplyConfig(config Config) error {
	normalized, err := config.Normalize()
	if err != nil {
		return err
	}
	var tlsConfig *tls.Config
	if normalized.Enabled && normalized.TLSMode != TLSDisabled {
		certificate, loadErr := tls.LoadX509KeyPair(normalized.CertificatePath, normalized.PrivateKeyPath)
		if loadErr != nil {
			return fmt.Errorf("load FTP TLS certificate: %w", loadErr)
		}
		tlsConfig = &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
	}
	s.mu.RLock()
	wasRunning := s.running
	previousConfig := s.config
	previousTLSConfig := s.tlsConfig
	s.mu.RUnlock()
	if wasRunning {
		if err = s.Stop(); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.config = normalized
	s.tlsConfig = tlsConfig
	s.mu.Unlock()
	if normalized.Enabled {
		if err = s.Start(); err != nil {
			s.mu.Lock()
			s.config = previousConfig
			s.tlsConfig = previousTLSConfig
			s.mu.Unlock()
			if wasRunning {
				if rollbackErr := s.Start(); rollbackErr != nil {
					return fmt.Errorf("apply FTP configuration: %v; rollback failed: %w", err, rollbackErr)
				}
			}
			return err
		}
	}
	return nil
}
func (s *Server) removeSession(client *session) {
	s.mu.Lock()
	if _, ok := s.sessions[client]; ok {
		delete(s.sessions, client)
		s.active.Add(-1)
	}
	s.mu.Unlock()
}

func (s *Server) loginAllowed(address string, now time.Time) bool {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	attempt := s.authState[address]
	if now.Before(attempt.BlockedUntil) {
		return false
	}
	if !attempt.BlockedUntil.IsZero() || now.Sub(attempt.WindowStarted) > time.Duration(s.Config().LoginWindowSeconds)*time.Second {
		delete(s.authState, address)
	}
	return true
}

func (s *Server) recordLoginFailure(address string, now time.Time) {
	config := s.Config()
	s.authMu.Lock()
	defer s.authMu.Unlock()
	attempt := s.authState[address]
	if attempt.WindowStarted.IsZero() || now.Sub(attempt.WindowStarted) > time.Duration(config.LoginWindowSeconds)*time.Second {
		attempt = loginAttempt{WindowStarted: now}
	}
	attempt.Count++
	if attempt.Count >= config.LoginMaxAttempts {
		attempt.BlockedUntil = now.Add(time.Duration(config.LoginBlockSeconds) * time.Second)
	}
	s.authState[address] = attempt
}

func (s *Server) clearLoginFailures(address string) {
	s.authMu.Lock()
	delete(s.authState, address)
	s.authMu.Unlock()
}

type session struct {
	server      *Server
	conn        net.Conn
	reader      *bufio.Reader
	writer      *bufio.Writer
	remoteIP    net.IP
	username    string
	user        *User
	jail        *jail
	cwd         string
	tlsControl  bool
	protectData bool
	pbsz        bool
	restart     int64
	passive     net.Listener
	renameFrom  string
	closed      atomic.Bool
	transferMu  sync.Mutex
}

func (c *session) allowed(operation string) bool {
	c.server.mu.RLock()
	evaluator := c.server.accessEvaluator
	c.server.mu.RUnlock()
	if evaluator == nil {
		return true
	}
	protocol := "ftp"
	if c.tlsControl {
		protocol = "ftps"
	}
	storage := "*"
	if c.user != nil && c.user.StorageID != "" {
		storage = c.user.StorageID
	}
	return evaluator(c.remoteIP.String(), storage, protocol, operation)
}
func (c *session) canStore(path string, size int64) bool {
	c.server.mu.RLock()
	policy := c.server.writePolicy
	c.server.mu.RUnlock()
	if policy == nil {
		return true
	}
	storage := "*"
	if c.user != nil && c.user.StorageID != "" {
		storage = c.user.StorageID
	}
	return policy(storage, path, size)
}

func newSession(server *Server, conn net.Conn) *session {
	host, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
	return &session{server: server, conn: conn, reader: bufio.NewReader(conn), writer: bufio.NewWriter(conn), remoteIP: net.ParseIP(host), cwd: "/"}
}
func (c *session) close() {
	if c.closed.Swap(true) {
		return
	}
	if c.passive != nil {
		_ = c.passive.Close()
	}
	_ = c.conn.Close()
	c.server.removeSession(c)
}
func (c *session) reply(code int, message string) error {
	if strings.ContainsAny(message, "\r\n") {
		message = "Invalid response"
	}
	if _, err := fmt.Fprintf(c.writer, "%d %s\r\n", code, message); err != nil {
		return err
	}
	return c.writer.Flush()
}
func (c *session) multiline(code int, lines ...string) error {
	if len(lines) == 0 {
		return c.reply(code, "")
	}
	if _, err := fmt.Fprintf(c.writer, "%d-%s\r\n", code, lines[0]); err != nil {
		return err
	}
	for _, line := range lines[1:] {
		if _, err := fmt.Fprintf(c.writer, " %s\r\n", line); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(c.writer, "%d End\r\n", code)
	if err == nil {
		err = c.writer.Flush()
	}
	return err
}
func (c *session) serve() {
	defer c.close()
	_ = c.reply(220, "Helenatrix FTP/FTPS ready")
	for {
		_ = c.conn.SetDeadline(time.Now().Add(c.server.Config().IdleTimeout))
		line, err := c.reader.ReadString('\n')
		if err != nil {
			return
		}
		if len(line) > 4096 {
			_ = c.reply(500, "Command line too long")
			return
		}
		line = strings.TrimRight(line, "\r\n")
		command, arg := splitCommand(line)
		if command == "" {
			_ = c.reply(500, "Empty command")
			continue
		}
		quit, upgrade := c.handle(command, arg)
		if quit {
			return
		}
		if upgrade {
			if err := c.upgradeTLS(); err != nil {
				return
			}
		}
	}
}
func splitCommand(line string) (string, string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", ""
	}
	separator := strings.IndexFunc(line, unicode.IsSpace)
	if separator < 0 {
		return strings.ToUpper(line), ""
	}
	return strings.ToUpper(line[:separator]), strings.TrimSpace(line[separator:])
}

func (c *session) handle(command, arg string) (bool, bool) {
	switch command {
	case "AUTH":
		if c.server.Config().TLSMode == TLSDisabled {
			return false, c.respond(502, "TLS is disabled")
		}
		if c.tlsControl {
			return false, c.respond(503, "TLS is already active")
		}
		if !strings.EqualFold(arg, "TLS") {
			return false, c.respond(504, "Only AUTH TLS is supported")
		}
		_ = c.reply(234, "AUTH TLS successful")
		return false, true
	case "FEAT":
		_ = c.multiline(211, "Features", "AUTH TLS", "PBSZ", "PROT", "EPSV", "PASV", "UTF8", "SIZE", "MDTM", "REST STREAM")
		return false, false
	case "SYST":
		return false, c.respond(215, "UNIX Type: L8")
	case "OPTS":
		if strings.EqualFold(arg, "UTF8 ON") {
			return false, c.respond(200, "UTF8 enabled")
		}
		return false, c.respond(501, "Unsupported option")
	case "NOOP":
		return false, c.respond(200, "OK")
	case "QUIT":
		// Release the slot before the client starts its next connection.
		c.server.removeSession(c)
		_ = c.reply(221, "Goodbye")
		return true, false
	case "PBSZ":
		if !c.tlsControl {
			return false, c.respond(503, "TLS required first")
		}
		if arg != "0" {
			return false, c.respond(501, "PBSZ must be 0")
		}
		c.pbsz = true
		return false, c.respond(200, "PBSZ=0")
	case "PROT":
		if !c.tlsControl {
			return false, c.respond(503, "TLS required first")
		}
		if !c.pbsz {
			return false, c.respond(503, "PBSZ required first")
		}
		switch strings.ToUpper(arg) {
		case "P":
			c.protectData = true
			return false, c.respond(200, "Private data channel enabled")
		case "C":
			if c.server.Config().TLSMode == TLSRequired {
				return false, c.respond(534, "Private data channel required")
			}
			c.protectData = false
			return false, c.respond(200, "Clear data channel enabled")
		default:
			return false, c.respond(504, "PROT must be P or C")
		}
	case "USER":
		if c.server.Config().TLSMode == TLSRequired && !c.tlsControl {
			return false, c.respond(534, "TLS required before login")
		}
		c.username = arg
		c.user = nil
		c.jail = nil
		return false, c.respond(331, "Password required")
	case "PASS":
		return false, c.login(arg)
	}
	if c.user == nil {
		return false, c.respond(530, "Please login with USER and PASS")
	}
	switch command {
	case "PWD", "XPWD":
		return false, c.respond(257, fmt.Sprintf("\"%s\"", c.cwd))
	case "CWD":
		return false, c.changeDir(arg)
	case "CDUP", "XCUP":
		return false, c.changeDir("..")
	case "TYPE":
		if arg == "I" || arg == "A" {
			return false, c.respond(200, "Type set")
		}
		return false, c.respond(504, "Only TYPE I and A are supported")
	case "PASV":
		return false, c.enterPassive(false)
	case "EPSV":
		return false, c.enterPassive(true)
	case "PORT", "EPRT":
		return false, c.respond(502, "Active mode is disabled")
	case "LIST":
		return false, c.startList(arg, false)
	case "NLST":
		return false, c.startList(arg, true)
	case "RETR":
		return false, c.startDownload(arg)
	case "STOR":
		return false, c.startUpload(arg, false)
	case "APPE":
		return false, c.startUpload(arg, true)
	case "REST":
		offset, err := strconv.ParseInt(arg, 10, 64)
		if err != nil || offset < 0 {
			return false, c.respond(501, "Invalid restart offset")
		}
		c.restart = offset
		return false, c.respond(350, "Restart position accepted")
	case "SIZE":
		return false, c.size(arg)
	case "MDTM":
		return false, c.modified(arg)
	case "DELE":
		return false, c.deleteFile(arg)
	case "MKD", "XMKD":
		return false, c.makeDir(arg)
	case "RMD", "XRMD":
		return false, c.removeDir(arg)
	case "RNFR":
		return false, c.renameStart(arg)
	case "RNTO":
		return false, c.renameFinish(arg)
	default:
		return false, c.respond(502, "Command not implemented")
	}
}
func (c *session) respond(code int, message string) bool { _ = c.reply(code, message); return false }
func (c *session) upgradeTLS() error {
	config := c.server.Config()
	tlsConfig := c.server.TLSConfig()
	if tlsConfig == nil {
		return errors.New("FTP TLS configuration is unavailable")
	}
	tlsConn := tls.Server(c.conn, tlsConfig)
	_ = tlsConn.SetDeadline(time.Now().Add(time.Duration(config.ConnectionSeconds) * time.Second))
	if err := tlsConn.Handshake(); err != nil {
		return err
	}
	c.conn = tlsConn
	c.reader = bufio.NewReader(tlsConn)
	c.writer = bufio.NewWriter(tlsConn)
	c.tlsControl = true
	return nil
}
func (c *session) login(password string) bool {
	if c.username == "" {
		return c.respond(503, "USER required first")
	}
	address := c.remoteIP.String()
	if !c.server.loginAllowed(address, time.Now()) {
		c.server.logger.Printf("FTP authentication blocked remote=%s user=%q", c.conn.RemoteAddr(), c.username)
		return c.respond(421, "Too many authentication failures; try again later")
	}
	user, ok := c.server.users.Authenticate(c.username, password)
	if !ok {
		c.server.recordLoginFailure(address, time.Now())
		time.Sleep(200 * time.Millisecond)
		c.server.logger.Printf("FTP authentication failed remote=%s user=%q", c.conn.RemoteAddr(), c.username)
		return c.respond(530, "Authentication failed")
	}
	c.server.clearLoginFailures(address)
	j, err := newJail(user.Root)
	if err != nil {
		return c.respond(530, "User root unavailable")
	}
	c.user = &user
	c.jail = j
	c.cwd = "/"
	c.server.logger.Printf("FTP authenticated remote=%s user=%q tls=%t", c.conn.RemoteAddr(), user.Username, c.tlsControl)
	return c.respond(230, "Login successful")
}
func (c *session) changeDir(name string) bool {
	virtual, real, err := c.jail.existing(c.cwd, name)
	if err != nil {
		return c.respond(550, "Directory unavailable")
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() {
		return c.respond(550, "Directory unavailable")
	}
	c.cwd = virtual
	return c.respond(250, "Directory changed")
}

func (c *session) enterPassive(extended bool) bool {
	if c.passive != nil {
		_ = c.passive.Close()
		c.passive = nil
	}
	config := c.server.Config()
	host := config.ListenAddress
	if host == "0.0.0.0" || host == "::" || strings.EqualFold(host, "localhost") {
		local, _, _ := net.SplitHostPort(c.conn.LocalAddr().String())
		host = local
	}
	count := config.PassivePortEnd - config.PassivePortStart + 1
	start := int((c.server.passiveCursor.Add(1) - 1) % uint32(count))
	for offset := 0; offset < count; offset++ {
		port := config.PassivePortStart + (start+offset)%count
		ln, err := net.Listen("tcp", net.JoinHostPort(config.ListenAddress, strconv.Itoa(port)))
		if err != nil {
			continue
		}
		c.passive = ln
		if extended {
			return c.respond(229, fmt.Sprintf("Entering Extended Passive Mode (|||%d|)", port))
		}
		public := config.PublicHost
		if public == "" {
			public = host
		}
		ip := net.ParseIP(public).To4()
		if ip == nil {
			_ = ln.Close()
			c.passive = nil
			return c.respond(522, "Use EPSV with IPv6")
		}
		return c.respond(227, fmt.Sprintf("Entering Passive Mode (%d,%d,%d,%d,%d,%d)", ip[0], ip[1], ip[2], ip[3], port/256, port%256))
	}
	return c.respond(425, "No passive ports available")
}
func (c *session) openData() (net.Conn, error) {
	ln := c.passive
	c.passive = nil
	if ln == nil {
		return nil, errors.New("passive mode required")
	}
	defer ln.Close()
	config := c.server.Config()
	_ = ln.(*net.TCPListener).SetDeadline(time.Now().Add(time.Duration(config.ConnectionSeconds) * time.Second))
	conn, err := ln.Accept()
	if err != nil {
		return nil, err
	}
	host, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
	if remote := net.ParseIP(host); remote == nil || !remote.Equal(c.remoteIP) {
		_ = conn.Close()
		return nil, errors.New("data connection IP mismatch")
	}
	if config.TLSMode == TLSRequired && !c.protectData {
		_ = conn.Close()
		return nil, errors.New("private data channel required")
	}
	if c.protectData {
		tlsConfig := c.server.TLSConfig()
		if tlsConfig == nil {
			_ = conn.Close()
			return nil, errors.New("FTP TLS configuration is unavailable")
		}
		tlsConn := tls.Server(conn, tlsConfig)
		if err := tlsConn.Handshake(); err != nil {
			_ = conn.Close()
			return nil, err
		}
		conn = tlsConn
	}
	_ = conn.SetDeadline(time.Now().Add(config.IdleTimeout))
	return conn, nil
}
func (c *session) runTransfer(event TransferEvent, fn func(net.Conn) (int64, error)) bool {
	if c.passive == nil {
		return c.respond(425, "Use PASV or EPSV first")
	}
	c.transferMu.Lock()
	defer c.transferMu.Unlock()
	if err := c.reply(150, "Opening data connection"); err != nil {
		return false
	}
	data, err := c.openData()
	if err != nil {
		_ = c.reply(425, "Cannot open data connection")
		return false
	}
	event.StartedAt = time.Now().UTC()
	event.ID = newEventID()
	event.Type = "started"
	c.server.publishTransfer(event)
	bytes, err := fn(data)
	_ = data.Close()
	event.Bytes = bytes
	event.CompletedAt = time.Now().UTC()
	if err != nil {
		event.Error = err.Error()
		_ = c.reply(426, "Transfer aborted")
	} else {
		_ = c.reply(226, "Transfer complete")
	}
	event.Type = "completed"
	if err != nil {
		event.Type = "failed"
	}
	c.server.publishTransfer(event)
	return false
}

func (s *Server) publishTransfer(event TransferEvent) {
	s.mu.RLock()
	handler := s.onTransfer
	s.mu.RUnlock()
	if handler != nil {
		handler(event)
	}
}

func newEventID() string {
	return fmt.Sprintf("ftp-%d", time.Now().UTC().UnixNano())
}

func (c *session) startList(arg string, namesOnly bool) bool {
	if !c.allowed("list") {
		return c.respond(550, "Access policy denied")
	}
	if !c.user.CanRead {
		return c.respond(550, "Read permission denied")
	}
	name := strings.TrimSpace(arg)
	if strings.HasPrefix(name, "-") {
		fields := strings.Fields(name)
		if len(fields) > 1 {
			name = fields[len(fields)-1]
		} else {
			name = ""
		}
	}
	if name == "" {
		name = "."
	}
	_, real, err := c.jail.existing(c.cwd, name)
	if err != nil {
		return c.respond(550, "Path unavailable")
	}
	entries, err := os.ReadDir(real)
	if err != nil {
		return c.respond(550, "Path unavailable")
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return c.runTransfer(TransferEvent{Username: c.user.Username, RemoteAddress: c.conn.RemoteAddr().String(), Direction: "list", Path: name}, func(data net.Conn) (int64, error) {
		writer := bufio.NewWriter(data)
		var total int64
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil {
				return total, err
			}
			line := entry.Name() + "\r\n"
			if !namesOnly {
				line = fmt.Sprintf("%s 1 owner group %12d %s %02d %02d:%02d %s\r\n", ftpFileMode(info), info.Size(), info.ModTime().Format("Jan"), info.ModTime().Day(), info.ModTime().Hour(), info.ModTime().Minute(), entry.Name())
			}
			n, err := writer.WriteString(line)
			total += int64(n)
			if err != nil {
				return total, err
			}
		}
		return total, writer.Flush()
	})
}
func (c *session) startDownload(name string) bool {
	if !c.allowed("download") {
		return c.respond(550, "Access policy denied")
	}
	if !c.user.CanRead {
		return c.respond(550, "Read permission denied")
	}
	virtual, real, err := c.jail.existing(c.cwd, name)
	if err != nil {
		return c.respond(550, "File unavailable")
	}
	file, err := os.Open(real)
	if err != nil {
		return c.respond(550, "File unavailable")
	}
	defer file.Close()
	if c.restart > 0 {
		if _, err = file.Seek(c.restart, io.SeekStart); err != nil {
			return c.respond(551, "Invalid restart position")
		}
	}
	c.restart = 0
	return c.runTransfer(TransferEvent{Username: c.user.Username, RemoteAddress: c.conn.RemoteAddr().String(), Direction: "download", Path: virtual}, func(data net.Conn) (int64, error) {
		n, err := io.Copy(data, file)
		c.server.sent.Add(uint64(n))
		return n, err
	})
}
func (c *session) startUpload(name string, appendMode bool) bool {
	if !c.allowed("upload") {
		return c.respond(550, "Access policy denied")
	}
	if c.passive == nil {
		return c.respond(425, "Use PASV or EPSV first")
	}
	if !c.user.CanWrite {
		return c.respond(550, "Write permission denied")
	}
	virtual, real, err := c.jail.creatable(c.cwd, name)
	if err != nil {
		return c.respond(550, "File unavailable")
	}
	config := c.server.Config()
	maximum := config.MaxFileSizeMib << 20
	restartOffset := c.restart
	c.restart = 0
	originalSize := int64(0)
	fileExists := false
	if info, statErr := os.Stat(real); statErr == nil {
		originalSize = info.Size()
		fileExists = true
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return c.respond(550, "File unavailable")
	}
	if originalSize > maximum || restartOffset > maximum {
		return c.respond(552, "File size limit exceeded")
	}
	temporary, err := os.CreateTemp(filepath.Dir(real), ".ftp-upload-*.tmp")
	if err != nil {
		return c.respond(550, "File unavailable")
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	defer temporary.Close()
	_ = temporary.Chmod(0640)
	if fileExists && (appendMode || restartOffset > 0) {
		source, openErr := os.Open(real)
		if openErr != nil {
			return c.respond(550, "File unavailable")
		}
		_, copyErr := io.Copy(temporary, source)
		_ = source.Close()
		if copyErr != nil {
			return c.respond(550, "File unavailable")
		}
	}
	startOffset := int64(0)
	if appendMode {
		startOffset = originalSize
	} else if restartOffset > 0 {
		startOffset = restartOffset
	}
	if _, err = temporary.Seek(startOffset, io.SeekStart); err != nil {
		return c.respond(551, "Invalid restart position")
	}
	return c.runTransfer(TransferEvent{Username: c.user.Username, RemoteAddress: c.conn.RemoteAddr().String(), Direction: "upload", Path: virtual}, func(data net.Conn) (int64, error) {
		remaining := maximum - startOffset
		limited := &io.LimitedReader{R: data, N: remaining + 1}
		n, copyErr := io.Copy(temporary, limited)
		c.server.received.Add(uint64(n))
		if n > remaining {
			return n, errors.New("FTP file size limit exceeded")
		}
		if syncErr := temporary.Sync(); copyErr == nil {
			copyErr = syncErr
		}
		info, statErr := temporary.Stat()
		if copyErr == nil {
			copyErr = statErr
		}
		if closeErr := temporary.Close(); copyErr == nil {
			copyErr = closeErr
		}
		if copyErr != nil {
			return n, copyErr
		}
		c.server.mu.RLock()
		writeCommit := c.server.writeCommit
		c.server.mu.RUnlock()
		storageID := c.user.StorageID
		if storageID == "" {
			storageID = "*"
		}
		publish := func() error { return replaceUploadedFile(temporaryPath, real) }
		if writeCommit != nil {
			copyErr = writeCommit(storageID, real, info.Size(), publish)
		} else if !c.canStore(real, info.Size()) {
			copyErr = os.ErrPermission
		} else {
			copyErr = publish()
		}
		return n, copyErr
	})
}
func (c *session) size(name string) bool {
	if !c.user.CanRead {
		return c.respond(550, "Read permission denied")
	}
	_, real, err := c.jail.existing(c.cwd, name)
	if err != nil {
		return c.respond(550, "File unavailable")
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() {
		return c.respond(550, "File unavailable")
	}
	return c.respond(213, strconv.FormatInt(info.Size(), 10))
}
func (c *session) modified(name string) bool {
	if !c.user.CanRead {
		return c.respond(550, "Read permission denied")
	}
	_, real, err := c.jail.existing(c.cwd, name)
	if err != nil {
		return c.respond(550, "Path unavailable")
	}
	info, err := os.Stat(real)
	if err != nil {
		return c.respond(550, "Path unavailable")
	}
	return c.respond(213, info.ModTime().UTC().Format("20060102150405"))
}
func (c *session) deleteFile(name string) bool {
	if !c.allowed("modify") {
		return c.respond(550, "Access policy denied")
	}
	if !c.user.CanWrite {
		return c.respond(550, "Write permission denied")
	}
	_, real, err := c.jail.existing(c.cwd, name)
	if err != nil {
		return c.respond(550, "File unavailable")
	}
	info, err := os.Stat(real)
	if err != nil || info.IsDir() {
		return c.respond(550, "File unavailable")
	}
	if err = os.Remove(real); err != nil {
		return c.respond(550, "Delete failed")
	}
	return c.respond(250, "File deleted")
}
func (c *session) makeDir(name string) bool {
	if !c.allowed("modify") {
		return c.respond(550, "Access policy denied")
	}
	if !c.user.CanWrite {
		return c.respond(550, "Write permission denied")
	}
	virtual, real, err := c.jail.creatable(c.cwd, name)
	if err != nil {
		return c.respond(550, "Directory unavailable")
	}
	if err = os.Mkdir(real, 0750); err != nil {
		return c.respond(550, "Create directory failed")
	}
	return c.respond(257, fmt.Sprintf("\"%s\" created", virtual))
}
func (c *session) removeDir(name string) bool {
	if !c.allowed("modify") {
		return c.respond(550, "Access policy denied")
	}
	if !c.user.CanWrite {
		return c.respond(550, "Write permission denied")
	}
	_, real, err := c.jail.existing(c.cwd, name)
	if err != nil || real == c.jail.root {
		return c.respond(550, "Directory unavailable")
	}
	if err = os.Remove(real); err != nil {
		return c.respond(550, "Remove directory failed")
	}
	return c.respond(250, "Directory removed")
}
func (c *session) renameStart(name string) bool {
	if !c.allowed("modify") {
		return c.respond(550, "Access policy denied")
	}
	if !c.user.CanWrite {
		return c.respond(550, "Write permission denied")
	}
	_, real, err := c.jail.existing(c.cwd, name)
	if err != nil {
		return c.respond(550, "Path unavailable")
	}
	c.renameFrom = real
	return c.respond(350, "RNTO required")
}
func (c *session) renameFinish(name string) bool {
	if !c.allowed("modify") {
		return c.respond(550, "Access policy denied")
	}
	if c.renameFrom == "" {
		return c.respond(503, "RNFR required")
	}
	_, real, err := c.jail.creatable(c.cwd, name)
	if err != nil {
		return c.respond(550, "Destination unavailable")
	}
	from := c.renameFrom
	c.renameFrom = ""
	if err = os.Rename(from, real); err != nil {
		return c.respond(550, "Rename failed")
	}
	return c.respond(250, "Rename successful")
}
