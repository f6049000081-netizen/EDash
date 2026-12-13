package kyb

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// Scanner checks a file for malware before it is stored and again before staff open it, because staff
// open what applicants send, and that is a classic way into a company.
type Scanner interface {
	// Scan returns the name of what it found ("" when the file is clean), or ErrScanUnavailable.
	Scan(ctx context.Context, data []byte) (found string, err error)
}

var (
	// ErrScanUnavailable: the scanner couldn't be reached or gave no answer. Files are neither taken nor
	// opened without a scan.
	ErrScanUnavailable = errors.New("kyb: malware scanner unavailable")
	// ErrInfected: the scanner found malware in the file.
	ErrInfected = errors.New("kyb: the file contains malware")
)

// ClamAV talks to clamd over TCP with the INSTREAM command (clamd's own protocol, no client library).
type ClamAV struct {
	Addr    string        // host:port of clamd, usually port 3310
	Timeout time.Duration // for the whole scan; 0 means 60 s
}

const clamChunk = 64 << 10

func (c *ClamAV) Scan(ctx context.Context, data []byte) (string, error) {
	timeout := c.Timeout
	if timeout == 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", c.Addr)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrScanUnavailable, err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}

	if _, err := conn.Write([]byte("zINSTREAM\x00")); err != nil {
		return "", fmt.Errorf("%w: %v", ErrScanUnavailable, err)
	}
	var size [4]byte
	for off := 0; off < len(data); off += clamChunk {
		chunk := data[off:min(off+clamChunk, len(data))]
		binary.BigEndian.PutUint32(size[:], uint32(len(chunk)))
		if _, err := conn.Write(size[:]); err != nil {
			return "", fmt.Errorf("%w: %v", ErrScanUnavailable, err)
		}
		if _, err := conn.Write(chunk); err != nil {
			return "", fmt.Errorf("%w: %v", ErrScanUnavailable, err)
		}
	}
	binary.BigEndian.PutUint32(size[:], 0)
	if _, err := conn.Write(size[:]); err != nil {
		return "", fmt.Errorf("%w: %v", ErrScanUnavailable, err)
	}

	reply, err := io.ReadAll(io.LimitReader(conn, 4<<10))
	if err != nil && len(reply) == 0 {
		return "", fmt.Errorf("%w: %v", ErrScanUnavailable, err)
	}
	return parseClamReply(string(bytes.TrimRight(reply, "\x00\n")))
}

// parseClamReply reads "stream: OK", "stream: <signature> FOUND" or "... ERROR".
func parseClamReply(r string) (string, error) {
	r = strings.TrimSpace(r)
	switch {
	case r == "stream: OK":
		return "", nil
	case strings.HasPrefix(r, "stream: ") && strings.HasSuffix(r, " FOUND"):
		found := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(r, "stream: "), " FOUND"))
		if found == "" {
			found = "unknown"
		}
		return found, nil
	}
	return "", fmt.Errorf("%w: clamd answered %q", ErrScanUnavailable, r)
}
