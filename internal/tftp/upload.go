package tftp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (s *Server) handleWriteRequest(client *net.UDPAddr, request request, config Config) {
	transfer, expectedSize, err := negotiateWrite(request.options, config.Timeout)
	if err != nil {
		s.sendListenerError(client, errOptionFailed, err.Error())
		return
	}
	storageID := config.UploadStorageID
	if config.StorageResolver != nil {
		if _, resolved, resolveErr := config.StorageResolver(client.IP.String(), config.UploadStorageID, request.filename, true); resolveErr != nil {
			s.sendListenerError(client, errAccessViolation, "access denied")
			return
		} else {
			storageID = resolved
		}
	}
	if config.StorageResolver == nil && !s.storageAllowed(client.IP, storageID, "upload") {
		s.sendListenerError(client, errAccessViolation, "access denied")
		return
	}
	target, _, release, err := s.reserveUploadTarget(client.IP.String(), request.filename, config)
	if err != nil {
		code := uint16(errAccessViolation)
		message := "access denied"
		if errors.Is(err, os.ErrExist) {
			code = errFileExists
			message = "file already exists"
		}
		config.Logger.Printf("upload denied client=%s file=%q reason=%v", client, request.filename, err)
		s.sendListenerError(client, code, message)
		return
	}
	defer release()

	temporary, err := os.CreateTemp(filepath.Dir(target), ".tftp-upload-*")
	if err != nil {
		config.Logger.Printf("create upload failed client=%s file=%q: %v", client, request.filename, err)
		s.sendListenerError(client, errDiskFull, "could not create upload")
		return
	}
	temporaryPath := temporary.Name()
	removeTemporary := true
	defer func() {
		_ = temporary.Close()
		if removeTemporary {
			_ = os.Remove(temporaryPath)
		}
	}()

	conn, err := net.DialUDP("udp", nil, client)
	if err != nil {
		config.Logger.Printf("connect upload client=%s: %v", client, err)
		return
	}
	defer conn.Close()

	initialResponse := acknowledgementPacket(0)
	if len(transfer.options) > 0 {
		initialResponse = optionACKPacket(transfer.options)
	}
	config.Logger.Printf("upload started client=%s file=%q expected-size=%d blocksize=%d", client, request.filename, expectedSize, transfer.blockSize)
	started := time.Now()
	transferID := s.registry.StartDirection(client.String(), request.filename, expectedSize, "upload")
	transferred, transferErr := s.receiveFile(conn, temporary, transfer, config.Retries, config.MaxTransferDuration, initialResponse, expectedSize, func(bytes int64) {
		s.registry.Progress(transferID, bytes)
	})
	received := transferErr == nil
	if transferErr == nil {
		transferErr = temporary.Sync()
	}
	if closeErr := temporary.Close(); transferErr == nil {
		transferErr = closeErr
	}
	if transferErr == nil {
		commit := func() error { return publishUpload(temporaryPath, target) }
		if config.WriteCommit != nil {
			transferErr = config.WriteCommit(storageID, target, transferred, commit)
		} else {
			if config.WritePolicy != nil && !config.WritePolicy(storageID, target, transferred) {
				transferErr = os.ErrPermission
			} else {
				transferErr = commit()
			}
		}
	}
	// File sync and quota checks can outlive the last DATA deadline.
	if received {
		_ = conn.SetWriteDeadline(time.Now().Add(transfer.timeout))
	}
	if transferErr == nil {
		removeTemporary = false
		// A full final block is followed by a zero-length DATA packet.
		last := uint16(transferred/int64(transfer.blockSize) + 1)
		_, transferErr = conn.Write(acknowledgementPacket(last))
	} else if received {
		_, _ = conn.Write(errorPacket(errUndefined, "could not commit upload"))
	}
	s.registry.Finish(transferID, transferErr)
	if transferErr != nil {
		config.Logger.Printf("upload failed client=%s file=%q: %v", client, request.filename, transferErr)
		return
	}
	config.Logger.Printf("upload completed client=%s file=%q size=%d duration=%s", client, request.filename, transferred, time.Since(started).Round(time.Millisecond))
}

func publishUpload(temporary, target string) error {
	if _, err := os.Lstat(target); os.IsNotExist(err) {
		return os.Rename(temporary, target)
	} else if err != nil {
		return err
	}
	backup, err := os.CreateTemp(filepath.Dir(target), ".tftp-replaced-*")
	if err != nil {
		return err
	}
	backupName := backup.Name()
	_ = backup.Close()
	_ = os.Remove(backupName)
	if err = os.Rename(target, backupName); err != nil {
		return err
	}
	if err = os.Rename(temporary, target); err != nil {
		_ = os.Rename(backupName, target)
		return err
	}
	return os.Remove(backupName)
}

func (s *Server) reserveUploadTarget(client, filename string, config Config) (string, string, func(), error) {
	target, storageID, err := "", config.UploadStorageID, error(nil)
	if config.StorageResolver != nil {
		target, storageID, err = config.StorageResolver(client, config.UploadStorageID, filename, true)
	} else {
		target, err = securePath(s.UploadRoot(), filename)
	}
	if err != nil {
		return "", storageID, nil, err
	}
	if strings.HasPrefix(filepath.Base(target), ".tftp-upload-") {
		return "", storageID, nil, errors.New("reserved upload filename")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return "", storageID, nil, err
	}
	if config.StorageResolver == nil {
		target, err = securePath(s.UploadRoot(), filename)
		if err != nil {
			return "", storageID, nil, err
		}
	}
	key := strings.ToLower(filepath.Clean(target))
	s.uploadTargetMu.Lock()
	if _, exists := s.uploadTargets[key]; exists {
		s.uploadTargetMu.Unlock()
		return "", storageID, nil, os.ErrExist
	}
	if _, err := os.Lstat(target); err == nil && config.WritePolicy == nil && config.WriteCommit == nil {
		s.uploadTargetMu.Unlock()
		return "", storageID, nil, os.ErrExist
	} else if err != nil && !os.IsNotExist(err) {
		s.uploadTargetMu.Unlock()
		return "", storageID, nil, err
	}
	s.uploadTargets[key] = struct{}{}
	s.uploadTargetMu.Unlock()
	release := func() {
		s.uploadTargetMu.Lock()
		delete(s.uploadTargets, key)
		s.uploadTargetMu.Unlock()
	}
	return target, storageID, release, nil
}

func (s *Server) receiveFile(conn *net.UDPConn, writer io.Writer, transfer transferOptions, retries int, maxDuration time.Duration, initialResponse []byte, expectedSize int64, progress func(int64)) (int64, error) {
	buffer := make([]byte, maxBlockSize+4)
	response := initialResponse
	expectedBlock := uint16(1)
	var transferred int64
	var deadline time.Time
	if maxDuration > 0 {
		deadline = time.Now().Add(maxDuration)
	}
	for {
		received := false
		for attempt := 0; attempt < retries; attempt++ {
			attemptTimeout := transfer.timeout
			if !deadline.IsZero() {
				remaining := time.Until(deadline)
				if remaining <= 0 {
					return transferred, errors.New("maximum transfer duration exceeded")
				}
				if remaining < attemptTimeout {
					attemptTimeout = remaining
				}
			}
			if err := conn.SetDeadline(time.Now().Add(attemptTimeout)); err != nil {
				return transferred, err
			}
			if _, err := conn.Write(response); err != nil {
				return transferred, err
			}
			n, err := conn.Read(buffer)
			if err != nil {
				var netErr net.Error
				if errors.As(err, &netErr) && netErr.Timeout() {
					continue
				}
				return transferred, err
			}
			if n >= 2 && binary.BigEndian.Uint16(buffer[:2]) == opERROR {
				return transferred, errors.New("client reported a TFTP error")
			}
			if n < 4 || binary.BigEndian.Uint16(buffer[:2]) != opDATA {
				continue
			}
			block := binary.BigEndian.Uint16(buffer[2:4])
			if block == expectedBlock-1 {
				continue
			}
			if block != expectedBlock {
				continue
			}
			payload := buffer[4:n]
			if transferred+int64(len(payload)) > maxUploadSize {
				_, _ = conn.Write(errorPacket(errDiskFull, "upload exceeds 1 GiB limit"))
				return transferred, errors.New("upload exceeds 1 GiB limit")
			}
			written, err := writer.Write(payload)
			if err != nil || written != len(payload) {
				_, _ = conn.Write(errorPacket(errDiskFull, "could not store upload"))
				if err != nil {
					return transferred, err
				}
				return transferred, io.ErrShortWrite
			}
			transferred += int64(written)
			if progress != nil {
				progress(transferred)
			}
			ack := acknowledgementPacket(block)
			if len(payload) < transfer.blockSize {
				if expectedSize >= 0 && transferred != expectedSize {
					_, _ = conn.Write(errorPacket(errUndefined, "upload size does not match tsize"))
					return transferred, errors.New("upload size does not match tsize")
				}
				// The caller acknowledges only after the durable write and rename.
				return transferred, nil
			}
			response = ack
			expectedBlock++
			received = true
			break
		}
		if !received {
			return transferred, fmt.Errorf("timeout waiting for DATA block %d", expectedBlock)
		}
	}
}

func negotiateWrite(options map[string]string, defaultTimeout time.Duration) (transferOptions, int64, error) {
	result := transferOptions{blockSize: defaultBlockSize, timeout: defaultTimeout, options: make(map[string]string)}
	expectedSize := int64(-1)
	if value, ok := options["blksize"]; ok {
		blockSize, err := parseDecimal(value)
		if err != nil || blockSize < minBlockSize || blockSize > maxBlockSize {
			return transferOptions{}, 0, errors.New("invalid blksize option")
		}
		result.blockSize = blockSize
		result.options["blksize"] = fmt.Sprint(blockSize)
	}
	if value, ok := options["timeout"]; ok {
		seconds, err := parseDecimal(value)
		if err != nil || seconds < 1 || seconds > 255 {
			return transferOptions{}, 0, errors.New("invalid timeout option")
		}
		result.timeout = time.Duration(seconds) * time.Second
		result.options["timeout"] = fmt.Sprint(seconds)
	}
	if value, ok := options["tsize"]; ok {
		size, err := parseUploadSize(value)
		if err != nil {
			return transferOptions{}, 0, err
		}
		expectedSize = size
		result.options["tsize"] = value
	}
	return result, expectedSize, nil
}

func parseUploadSize(value string) (int64, error) {
	if value == "" {
		return 0, errors.New("invalid tsize option")
	}
	var size int64
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return 0, errors.New("invalid tsize option")
		}
		next := int64(digit - '0')
		if size > (maxUploadSize-next)/10 {
			return 0, errors.New("upload exceeds 1 GiB limit")
		}
		size = size*10 + next
	}
	return size, nil
}

func acknowledgementPacket(block uint16) []byte {
	packet := []byte{0, opACK, 0, 0}
	binary.BigEndian.PutUint16(packet[2:], block)
	return packet
}
