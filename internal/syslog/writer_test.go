package syslog

import (
	"bufio"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestWriterSendsRFC5424UDP(t *testing.T) {
	listener, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	address := listener.LocalAddr().(*net.UDPAddr)
	writer, err := New(Config{Enabled: true, Address: "127.0.0.1", Port: address.Port, Protocol: "udp", Facility: 16}, "helenatrix")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("download completed\n")); err != nil {
		t.Fatal(err)
	}
	_ = listener.SetReadDeadline(time.Now().Add(time.Second))
	buffer := make([]byte, 2048)
	n, _, err := listener.ReadFrom(buffer)
	if err != nil {
		t.Fatal(err)
	}
	message := string(buffer[:n])
	if !strings.HasPrefix(message, "<134>1 ") || !strings.Contains(message, " helenatrix ") || !strings.HasSuffix(message, "download completed") {
		t.Fatalf("unexpected syslog message: %q", message)
	}
}

func TestWriterSendsOctetCountedTCP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	result := make(chan string, 1)
	go func() {
		connection, acceptErr := listener.Accept()
		if acceptErr != nil {
			result <- ""
			return
		}
		defer connection.Close()
		_ = connection.SetReadDeadline(time.Now().Add(time.Second))
		reader := bufio.NewReader(connection)
		lengthValue, readErr := reader.ReadString(' ')
		if readErr != nil {
			result <- ""
			return
		}
		length, parseErr := strconv.Atoi(strings.TrimSpace(lengthValue))
		if parseErr != nil {
			result <- ""
			return
		}
		payload := make([]byte, length)
		if _, readErr := io.ReadFull(reader, payload); readErr != nil {
			result <- ""
			return
		}
		result <- string(payload)
	}()
	address := listener.Addr().(*net.TCPAddr)
	writer, err := New(Config{Enabled: true, Address: "127.0.0.1", Port: address.Port, Protocol: "tcp", Facility: 17}, "helenatrix")
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Test(); err != nil {
		t.Fatal(err)
	}
	if message := <-result; !strings.HasPrefix(message, "<142>1 ") || !strings.HasSuffix(message, "syslog connection test successful") {
		t.Fatalf("unexpected TCP syslog message: %q", message)
	}
}

func TestWriterIgnoresUnavailableCollector(t *testing.T) {
	writer, err := New(Config{Enabled: true, Address: "127.0.0.1", Port: 1, Protocol: "tcp", Facility: 16}, "helenatrix")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := writer.Write([]byte("message")); err != nil || n != len("message") {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestWriterSendsWarningSeverity(t *testing.T) {
	listener, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	address := listener.LocalAddr().(*net.UDPAddr)
	writer, err := New(Config{Enabled: true, Address: "127.0.0.1", Port: address.Port, Protocol: "udp", Facility: 16}, "helenatrix")
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Warning("backup.rehearsal failed"); err != nil {
		t.Fatal(err)
	}
	_ = listener.SetReadDeadline(time.Now().Add(time.Second))
	buffer := make([]byte, 2048)
	n, _, err := listener.ReadFrom(buffer)
	if err != nil {
		t.Fatal(err)
	}
	if message := string(buffer[:n]); !strings.HasPrefix(message, "<132>1 ") || !strings.HasSuffix(message, "backup.rehearsal failed") {
		t.Fatalf("unexpected warning message: %q", message)
	}
}
