package sftpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"helenatrix/internal/ftpserver"
)

type Status struct {
	Enabled            bool   `json:"enabled"`
	Running            bool   `json:"running"`
	Address            string `json:"address"`
	ActiveConnections  int64  `json:"activeConnections"`
	HostKeyFingerprint string `json:"hostKeyFingerprint"`
}
type Server struct {
	mu              sync.RWMutex
	config          Config
	users           *ftpserver.UserStore
	logger          *log.Logger
	signer          ssh.Signer
	listener        net.Listener
	running         bool
	active          atomic.Int64
	accessEvaluator func(client, storage, protocol, operation string) bool
	writePolicy     func(storage, target string, size int64) bool
	writeCommit     func(storage, target string, size int64, commit func() error) error
}

func New(config Config, users *ftpserver.UserStore, logger *log.Logger) (*Server, error) {
	c, err := config.Normalize()
	if err != nil {
		return nil, err
	}
	if users == nil {
		return nil, errors.New("SFTP user store is required")
	}
	if logger == nil {
		logger = log.Default()
	}
	signer, err := loadOrCreateHostKey(c.HostKeyPath)
	if err != nil {
		return nil, err
	}
	return &Server{config: c, users: users, logger: logger, signer: signer}, nil
}
func (s *Server) Config() Config { s.mu.RLock(); defer s.mu.RUnlock(); return s.config }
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
func (s *Server) Status() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Status{Enabled: s.config.Enabled, Running: s.running, Address: s.config.Address(), ActiveConnections: s.active.Load(), HostKeyFingerprint: ssh.FingerprintSHA256(s.signer.PublicKey())}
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
		return errors.New("SFTP listener is already running")
	}
	ln, err := net.Listen("tcp", s.config.Address())
	if err != nil {
		return fmt.Errorf("listen for SFTP on %s: %w", s.config.Address(), err)
	}
	s.listener = ln
	s.running = true
	s.logger.Printf("SFTP listening on %s host_key=%s", ln.Addr(), ssh.FingerprintSHA256(s.signer.PublicKey()))
	go s.acceptLoop(ln)
	return nil
}
func (s *Server) Stop() error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return nil
	}
	ln := s.listener
	s.listener = nil
	s.running = false
	s.mu.Unlock()
	if ln != nil {
		return ln.Close()
	}
	return nil
}

func (s *Server) ApplyConfig(config Config) error {
	normalized, err := config.Normalize()
	if err != nil {
		return err
	}
	s.mu.RLock()
	previous, wasRunning := s.config, s.running
	s.mu.RUnlock()
	if normalized.HostKeyPath != previous.HostKeyPath {
		return errors.New("SFTP host key path cannot be changed at runtime")
	}
	if wasRunning {
		if err = s.Stop(); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.config = normalized
	s.mu.Unlock()
	if normalized.Enabled {
		if err = s.Start(); err != nil {
			s.mu.Lock()
			s.config = previous
			s.mu.Unlock()
			if wasRunning {
				if rollbackErr := s.Start(); rollbackErr != nil {
					return fmt.Errorf("apply SFTP configuration: %v; rollback failed: %w", err, rollbackErr)
				}
			}
			return err
		}
	}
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
			s.logger.Printf("SFTP accept error: %v", err)
			continue
		}
		if !s.acquireConnection(ln, 500*time.Millisecond) {
			_ = conn.Close()
			continue
		}
		go func() { defer s.active.Add(-1); defer conn.Close(); s.handle(conn) }()
	}
}

// Keep at most one accepted socket waiting per listener. Leave the rest in
// the bounded TCP backlog while previous SSH sessions finish closing.
func (s *Server) acquireConnection(ln net.Listener, wait time.Duration) bool {
	until := time.Now().Add(wait)
	for {
		s.mu.RLock()
		valid := s.running && s.listener == ln
		n := s.active.Load()
		ok := valid && n < int64(s.config.MaxConnections) && s.active.CompareAndSwap(n, n+1)
		s.mu.RUnlock()
		if ok || !valid || !time.Now().Before(until) {
			return ok
		}
		time.Sleep(5 * time.Millisecond)
	}
}
func (s *Server) handle(conn net.Conn) {
	config := s.Config()
	_ = conn.SetDeadline(time.Now().Add(time.Duration(config.IdleSeconds) * time.Second))
	sshConfig := &ssh.ServerConfig{NoClientAuth: false, PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		user, ok := s.users.Authenticate(meta.User(), string(password))
		if !ok {
			return nil, errors.New("authentication failed")
		}
		storage := user.StorageID
		if storage == "" {
			storage = "*"
		}
		return &ssh.Permissions{Extensions: map[string]string{"root": user.Root, "read": fmt.Sprint(user.CanRead), "write": fmt.Sprint(user.CanWrite), "storage": storage, "remote": meta.RemoteAddr().String()}}, nil
	}}
	sshConfig.AddHostKey(s.signer)
	connection, channels, requests, err := ssh.NewServerConn(conn, sshConfig)
	if err != nil {
		s.logger.Printf("SFTP SSH handshake rejected remote=%s", conn.RemoteAddr())
		return
	}
	defer connection.Close()
	go ssh.DiscardRequests(requests)
	for channelRequest := range channels {
		if channelRequest.ChannelType() != "session" {
			_ = channelRequest.Reject(ssh.UnknownChannelType, "SFTP sessions only")
			continue
		}
		channel, requests, err := channelRequest.Accept()
		if err != nil {
			continue
		}
		go s.handleChannel(channel, requests, connection.Permissions)
	}
}
func (s *Server) handleChannel(channel ssh.Channel, requests <-chan *ssh.Request, permissions *ssh.Permissions) {
	defer channel.Close()
	accepted := false
	for request := range requests {
		ok := false
		if request.Type == "subsystem" && len(request.Payload) >= 4 && string(request.Payload[4:]) == "sftp" && !accepted {
			ok = true
			accepted = true
		}
		_ = request.Reply(ok, nil)
		if !ok {
			continue
		}
		s.mu.RLock()
		evaluator, writePolicy, writeCommit := s.accessEvaluator, s.writePolicy, s.writeCommit
		s.mu.RUnlock()
		fs := &filesystem{root: permissions.Extensions["root"], read: permissions.Extensions["read"] == "true", write: permissions.Extensions["write"] == "true", storage: permissions.Extensions["storage"], remote: permissions.Extensions["remote"], access: evaluator, writePolicy: writePolicy, writeCommit: writeCommit}
		server := sftp.NewRequestServer(channel, sftp.Handlers{FileGet: fs, FilePut: fs, FileCmd: fs, FileList: fs})
		if err := server.Serve(); err != nil && !errors.Is(err, io.EOF) {
			s.logger.Printf("SFTP session failed: %v", err)
		}
		_ = server.Close()
		return
	}
}
