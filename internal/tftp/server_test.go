package tftp

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNewServerUsesStandardTFTPPortByDefault(t *testing.T) {
	server, err := NewServer(Config{
		Root:       t.TempDir(),
		UploadRoot: t.TempDir(),
		Logger:     log.New(io.Discard, "", 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	if address := server.RuntimeConfig().Address; address != ":69" {
		t.Fatalf("unexpected default TFTP address: %q", address)
	}
}

func TestApplyRuntimeConfigRebindsListener(t *testing.T) {
	server, err := NewServer(Config{
		Address:      "127.0.0.1:0",
		Root:         t.TempDir(),
		Timeout:      time.Second,
		Retries:      2,
		MaxTransfers: 10,
		Logger:       log.New(io.Discard, "", 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errors := make(chan error, 1)
	go func() { errors <- server.Serve(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for !server.Status().Running && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !server.Status().Running {
		t.Fatal("server did not start")
	}

	probe, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	newAddress := probe.LocalAddr().String()
	_ = probe.Close()
	if err := server.ApplyRuntimeConfig(RuntimeConfig{Address: newAddress, Timeout: 2 * time.Second, Retries: 4, MaxTransfers: 25}); err != nil {
		t.Fatal(err)
	}

	deadline = time.Now().Add(2 * time.Second)
	for server.Status().Address != newAddress && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if status := server.Status(); !status.Running || status.Address != newAddress || status.MaxTransfers != 25 {
		t.Fatalf("unexpected status after rebind: %+v", status)
	}
	if runtime := server.RuntimeConfig(); runtime.Timeout != 2*time.Second || runtime.Retries != 4 {
		t.Fatalf("unexpected runtime config: %+v", runtime)
	}
	generation := server.listenerGeneration.Load()
	if err := server.Restart(); err != nil {
		t.Fatal(err)
	}
	if status := server.Status(); !status.Running || status.Address != newAddress || server.listenerGeneration.Load() <= generation {
		t.Fatalf("unexpected status after restart: %+v", status)
	}
	if err := server.Stop(); err != nil {
		t.Fatal(err)
	}
	if status := server.Status(); status.Running {
		t.Fatalf("server still running after stop: %+v", status)
	}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	if status := server.Status(); !status.Running || status.Address != newAddress {
		t.Fatalf("unexpected status after start: %+v", status)
	}

	cancel()
	select {
	case err := <-errors:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not stop")
	}
}

func TestParseRequest(t *testing.T) {
	packet := append([]byte{0, opRRQ}, []byte("firmware/image.bin\x00octet\x00")...)
	request, err := parseRequest(packet)
	if err != nil {
		t.Fatal(err)
	}
	if request.opcode != opRRQ || request.filename != "firmware/image.bin" || request.mode != "octet" {
		t.Fatalf("unexpected request: %+v", request)
	}
}

func TestParseRequestPreservesFilenameBoundaries(t *testing.T) {
	for _, filename := range []string{
		"Überblick Größe 2026.txt",
		"release (final) + build_01 @ lab.bin",
		strings.Repeat("a", 220) + ".bin",
	} {
		t.Run(filename, func(t *testing.T) {
			packet := append([]byte{0, opRRQ}, []byte(filename+"\x00octet\x00")...)
			request, err := parseRequest(packet)
			if err != nil {
				t.Fatal(err)
			}
			if request.filename != filename {
				t.Fatalf("filename changed: got %q want %q", request.filename, filename)
			}
		})
	}
}

func TestSendAndWaitForACKHonorsTransferDeadline(t *testing.T) {
	listener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	connection, err := net.DialUDP("udp", nil, listener.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	server := &Server{}
	started := time.Now()
	err = server.sendAndWaitForACK(connection, 1, dataPacket(1, []byte("test")), time.Second, 5, nil, time.Now().Add(100*time.Millisecond))
	if err == nil || !strings.Contains(err.Error(), "maximum transfer duration") {
		t.Fatalf("unexpected error: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 500*time.Millisecond {
		t.Fatalf("deadline was not enforced promptly: %s", elapsed)
	}
}

func TestParseRequestWithOptions(t *testing.T) {
	packet := append([]byte{0, opRRQ}, []byte("image.bin\x00octet\x00blksize\x001024\x00tsize\x000\x00")...)
	request, err := parseRequest(packet)
	if err != nil {
		t.Fatal(err)
	}
	if request.options["blksize"] != "1024" || request.options["tsize"] != "0" {
		t.Fatalf("unexpected options: %v", request.options)
	}
}

func TestParseRequestRejectsMalformedPackets(t *testing.T) {
	packets := [][]byte{
		{0, opRRQ, 'a'},
		append([]byte{0, opRRQ}, []byte("file\x00octet\x00blksize\x00")...),
		append([]byte{0, opRRQ}, []byte("\x00octet\x00")...),
	}
	for _, packet := range packets {
		if _, err := parseRequest(packet); err == nil {
			t.Fatalf("expected malformed packet to fail: %v", packet)
		}
	}
}

func TestSecurePath(t *testing.T) {
	root := t.TempDir()
	path, err := securePath(root, "firmware/image.bin")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "firmware", "image.bin")
	if path != want {
		t.Fatalf("got %q, want %q", path, want)
	}

	for _, invalid := range []string{"../secret.txt", "firmware/../../secret.txt"} {
		if _, err := securePath(root, invalid); err == nil {
			t.Fatalf("expected path %q to be rejected", invalid)
		}
	}
}

func TestDataPacket(t *testing.T) {
	packet := dataPacket(7, []byte("abc"))
	if binary.BigEndian.Uint16(packet[:2]) != opDATA || binary.BigEndian.Uint16(packet[2:4]) != 7 || string(packet[4:]) != "abc" {
		t.Fatalf("unexpected packet: %v", packet)
	}
}

func TestNegotiateOptions(t *testing.T) {
	options, err := negotiate(map[string]string{
		"blksize": "1024",
		"timeout": "2",
		"tsize":   "0",
		"unknown": "ignored",
	}, 12345, DefaultTimeout)
	if err != nil {
		t.Fatal(err)
	}
	if options.blockSize != 1024 || options.timeout != 2*time.Second || options.options["tsize"] != "12345" {
		t.Fatalf("unexpected negotiated options: %+v", options)
	}
	if _, ok := options.options["unknown"]; ok {
		t.Fatal("unknown option must not be acknowledged")
	}
}

func TestNegotiateRejectsInvalidOptions(t *testing.T) {
	for name, options := range map[string]map[string]string{
		"small block":  {"blksize": "7"},
		"large block":  {"blksize": "65465"},
		"bad timeout":  {"timeout": "0"},
		"bad tsize":    {"tsize": "1"},
		"not a number": {"blksize": "abc"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := negotiate(options, 100, DefaultTimeout); err == nil {
				t.Fatal("expected negotiation to fail")
			}
		})
	}
}

func TestMultiBlockDownloadWithOptions(t *testing.T) {
	root := t.TempDir()
	want := bytes.Repeat([]byte("0123456789abcdef"), 300)
	if err := os.WriteFile(filepath.Join(root, "large.bin"), want, 0o600); err != nil {
		t.Fatal(err)
	}

	server, err := NewServer(Config{
		Root:         root,
		Timeout:      time.Second,
		Retries:      2,
		MaxTransfers: 1,
		Logger:       log.New(io.Discard, "", 0),
	})
	if err != nil {
		t.Fatal(err)
	}

	client, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}

	requestPacket := append([]byte{0, opRRQ}, []byte("large.bin\x00octet\x00blksize\x001024\x00tsize\x000\x00")...)
	done := make(chan struct{})
	go func() {
		defer close(done)
		server.handleRequest(client.LocalAddr().(*net.UDPAddr), requestPacket)
	}()

	var got bytes.Buffer
	remote := &net.UDPAddr{}
	expectedBlock := uint16(0)
	for {
		packet := make([]byte, maxBlockSize+4)
		n, sender, err := client.ReadFromUDP(packet)
		if err != nil {
			t.Fatal(err)
		}
		remote = sender
		opcode := binary.BigEndian.Uint16(packet[:2])
		if opcode == opOACK {
			if !bytes.Contains(packet[:n], []byte("blksize\x001024\x00")) || !bytes.Contains(packet[:n], []byte("tsize\x00"+strconv.Itoa(len(want))+"\x00")) {
				t.Fatalf("unexpected OACK: %q", packet[:n])
			}
			if _, err := client.WriteToUDP(ackPacket(0), remote); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if opcode != opDATA || n < 4 {
			t.Fatalf("unexpected opcode %d", opcode)
		}
		block := binary.BigEndian.Uint16(packet[2:4])
		expectedBlock++
		if block != expectedBlock {
			t.Fatalf("got block %d, want %d", block, expectedBlock)
		}
		got.Write(packet[4:n])
		if _, err := client.WriteToUDP(ackPacket(block), remote); err != nil {
			t.Fatal(err)
		}
		if n-4 < 1024 {
			break
		}
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("server did not finish transfer")
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Fatalf("download differs: got %d bytes, want %d", got.Len(), len(want))
	}
}

func ackPacket(block uint16) []byte {
	packet := []byte{0, opACK, 0, 0}
	binary.BigEndian.PutUint16(packet[2:], block)
	return packet
}

func TestOptionACKPacketOrder(t *testing.T) {
	packet := optionACKPacket(map[string]string{"tsize": "10", "blksize": "1024", "timeout": "2"})
	want := "\x00\x06blksize\x001024\x00timeout\x002\x00tsize\x0010\x00"
	if string(packet) != want {
		t.Fatalf("got %q, want %q", packet, want)
	}
}

func Example_optionACKPacket() {
	fmt.Printf("%q", optionACKPacket(map[string]string{"blksize": "1024"}))
	// Output: "\x00\x06blksize\x001024\x00"
}
