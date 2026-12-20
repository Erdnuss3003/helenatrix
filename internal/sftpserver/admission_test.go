package sftpserver

import (
	"testing"
	"time"
)

func TestBoundedAdmission(t *testing.T) {
	s := &Server{running: true, config: Config{MaxConnections: 1}}
	if !s.acquireConnection(nil, 0) || s.acquireConnection(nil, time.Millisecond) {
		t.Fatal("connection limit not enforced")
	}
	time.AfterFunc(15*time.Millisecond, func() { s.active.Add(-1) })
	if !s.acquireConnection(nil, time.Second) || s.active.Load() != 1 {
		t.Fatal("slot not reused")
	}
	s.running = false
	s.active.Add(-1)
	if s.acquireConnection(nil, 0) {
		t.Fatal("stopped listener accepted connection")
	}
}
