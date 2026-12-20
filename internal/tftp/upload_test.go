package tftp

import (
	"bytes"
	"encoding/binary"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDuplicateWRQAtCapacity(t *testing.T) {
	s, err := NewServer(Config{Address: "127.0.0.1:0", Root: t.TempDir(), UploadRoot: t.TempDir(), UploadsEnabled: true, Timeout: time.Second, Retries: 3, MaxTransfers: 1})
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve(t.Context())
	end := time.Now().Add(2 * time.Second)
	for !s.Status().Running && time.Now().Before(end) {
		time.Sleep(time.Millisecond)
	}
	addr, err := net.ResolveUDPAddr("udp", s.Status().Address)
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(4 * time.Second))
	wrq := append([]byte{0, opWRQ}, []byte("repeat.bin\x00octet\x00")...)
	buf := make([]byte, 128)
	var peer *net.UDPAddr
	for range 2 {
		if _, err := c.WriteToUDP(wrq, addr); err != nil {
			t.Fatal(err)
		}
		n, from, err := c.ReadFromUDP(buf)
		if err != nil || !bytes.Equal(buf[:n], acknowledgementPacket(0)) || (peer != nil && peer.String() != from.String()) {
			t.Fatalf("expected ACK from original transfer, got %x (%v)", buf[:n], err)
		}
		peer = from
	}
	if _, err := c.WriteToUDP(dataPacket(1, []byte("ok")), peer); err != nil {
		t.Fatal(err)
	}
	if n, _, err := c.ReadFromUDP(buf); err != nil || !bytes.Equal(buf[:n], acknowledgementPacket(1)) {
		t.Fatal("missing final ACK", err)
	}
}

func TestMultiBlockUploadWithOptions(t *testing.T) {
	testMultiBlockUpload(t, false)
}

func TestUploadAckAfterSlowCommit(t *testing.T) {
	testMultiBlockUpload(t, true)
}

func testMultiBlockUpload(t *testing.T, slow bool) {
	uploadRoot := t.TempDir()
	cfg := Config{
		Root: t.TempDir(), UploadRoot: uploadRoot, UploadsEnabled: true,
		Timeout: time.Second, Retries: 2, MaxTransfers: 2, Logger: log.New(io.Discard, "", 0),
	}
	if slow {
		cfg.WriteCommit = func(_, _ string, _ int64, commit func() error) error {
			time.Sleep(cfg.Timeout + 50*time.Millisecond)
			return commit()
		}
	}
	server, err := NewServer(cfg)
	if err != nil {
		t.Fatal(err)
	}
	client, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_ = client.SetDeadline(time.Now().Add(5 * time.Second))

	want := bytes.Repeat([]byte("upload-data-"), 150)
	requestPacket := append([]byte{0, opWRQ}, []byte("incoming/test.bin\x00octet\x00blksize\x001024\x00tsize\x00"+itoa(len(want))+"\x00")...)
	done := make(chan struct{})
	go func() {
		defer close(done)
		server.handleRequest(client.LocalAddr().(*net.UDPAddr), requestPacket)
	}()

	packet := make([]byte, maxBlockSize+4)
	n, remote, err := client.ReadFromUDP(packet)
	if err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint16(packet[:2]) != opOACK || !bytes.Contains(packet[:n], []byte("tsize\x00"+itoa(len(want))+"\x00")) {
		t.Fatalf("unexpected OACK: %q", packet[:n])
	}
	for block, offset := uint16(1), 0; ; block++ {
		end := offset + 1024
		if end > len(want) {
			end = len(want)
		}
		if _, err := client.WriteToUDP(dataPacket(block, want[offset:end]), remote); err != nil {
			t.Fatal(err)
		}
		n, _, err = client.ReadFromUDP(packet)
		if err != nil {
			t.Fatal(err)
		}
		if n != 4 || binary.BigEndian.Uint16(packet[:2]) != opACK || binary.BigEndian.Uint16(packet[2:4]) != block {
			t.Fatalf("unexpected ACK: %v", packet[:n])
		}
		offset = end
		if end == len(want) {
			if data, err := os.ReadFile(filepath.Join(uploadRoot, "incoming", "test.bin")); err != nil || !bytes.Equal(data, want) {
				t.Fatalf("final ACK before publication: %v", err)
			}
			break
		}
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("server did not finish upload")
	}
	got, err := os.ReadFile(filepath.Join(uploadRoot, "incoming", "test.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("uploaded content differs: got %d bytes, want %d", len(got), len(want))
	}
	transfers := server.Transfers(false)
	if len(transfers) != 1 || transfers[0].Direction != "upload" || transfers[0].Status != "completed" {
		t.Fatalf("unexpected transfer history: %+v", transfers)
	}
}

func TestUploadDisabledAndExistingFileAreRejected(t *testing.T) {
	for _, test := range []struct {
		name           string
		uploadsEnabled bool
		createExisting bool
		wantCode       uint16
	}{
		{name: "disabled", wantCode: errAccessViolation},
		{name: "existing", uploadsEnabled: true, createExisting: true, wantCode: errFileExists},
	} {
		t.Run(test.name, func(t *testing.T) {
			uploadRoot := t.TempDir()
			if test.createExisting {
				if err := os.WriteFile(filepath.Join(uploadRoot, "file.bin"), []byte("original"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			server, err := NewServer(Config{Root: t.TempDir(), UploadRoot: uploadRoot, UploadsEnabled: test.uploadsEnabled, Timeout: time.Second, Retries: 1, MaxTransfers: 1, Logger: log.New(io.Discard, "", 0)})
			if err != nil {
				t.Fatal(err)
			}
			client, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			_ = client.SetDeadline(time.Now().Add(time.Second))
			server.handleRequest(client.LocalAddr().(*net.UDPAddr), append([]byte{0, opWRQ}, []byte("file.bin\x00octet\x00")...))
			packet := make([]byte, 256)
			n, _, err := client.ReadFromUDP(packet)
			if err != nil {
				t.Fatal(err)
			}
			if n < 4 || binary.BigEndian.Uint16(packet[:2]) != opERROR || binary.BigEndian.Uint16(packet[2:4]) != test.wantCode {
				t.Fatalf("unexpected error packet: %v", packet[:n])
			}
		})
	}
}

func TestParseUploadSizeRejectsOversizedAndOverflowingValues(t *testing.T) {
	for _, value := range []string{"1073741825", "999999999999999999999999999999999999"} {
		if _, err := parseUploadSize(value); err == nil {
			t.Fatalf("parseUploadSize(%q) unexpectedly succeeded", value)
		}
	}
	if size, err := parseUploadSize("1073741824"); err != nil || size != maxUploadSize {
		t.Fatalf("maximum upload size: size=%d err=%v", size, err)
	}
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	buffer := make([]byte, 0, 20)
	for value > 0 {
		buffer = append([]byte{byte('0' + value%10)}, buffer...)
		value /= 10
	}
	return string(buffer)
}
