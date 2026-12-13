package kyb_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"superapp/backend/internal/kyb"
	"superapp/backend/internal/kyb/kybtest"
)

func TestUploadsAndOpeningsAreScanned(t *testing.T) {
	e := setup(t)
	scanner := &kybtest.Scanner{}
	e.svc.Scanner = scanner
	owner := e.user()
	shop := e.shop(owner, false)

	// Malware is refused and never stored.
	bad := append(kybtest.Photo(uuid.NewString()), []byte(kybtest.EICAR)...)
	before := len(e.store.Objects)
	if _, err := e.svc.Upload(e.ctx, owner, shop, "owner_id", bad); !errors.Is(err, kyb.ErrInfected) {
		t.Fatalf("infected upload: %v", err)
	}
	if len(e.store.Objects) != before {
		t.Error("an infected file was stored")
	}

	// No answer from the scanner: nothing is taken.
	scanner.SetDown(true)
	if _, err := e.svc.Upload(e.ctx, owner, shop, "owner_id", kybtest.Photo(uuid.NewString())); !errors.Is(err, kyb.ErrScanUnavailable) {
		t.Fatalf("scanner down: %v", err)
	}
	scanner.SetDown(false)

	d, err := e.svc.Upload(e.ctx, owner, shop, "owner_id", kybtest.Photo(uuid.NewString()))
	if err != nil {
		t.Fatal(err)
	}
	if d.ScanResult != "clean" || d.ScannedAt == nil {
		t.Errorf("scan result %q at %v", d.ScanResult, d.ScannedAt)
	}

	// Opening scans again, and opens nothing while the scanner is down.
	n := scanner.Scans
	if _, data, err := e.svc.Open(e.ctx, d.ID); err != nil || len(data) == 0 {
		t.Fatalf("open: %v", err)
	}
	if scanner.Scans != n+1 {
		t.Error("open didn't scan")
	}
	scanner.SetDown(true)
	if _, data, err := e.svc.Open(e.ctx, d.ID); !errors.Is(err, kyb.ErrScanUnavailable) || data != nil {
		t.Errorf("open with scanner down: %v", err)
	}
}

func TestUploadsWithoutScannerAreMarkedUnscanned(t *testing.T) {
	e := setup(t)
	owner := e.user()
	shop := e.shop(owner, false)
	d, err := e.svc.Upload(e.ctx, owner, shop, "owner_id", kybtest.Photo(uuid.NewString()))
	if err != nil {
		t.Fatal(err)
	}
	if d.ScanResult != "unscanned" || d.ScannedAt != nil {
		t.Errorf("scan result %q at %v", d.ScanResult, d.ScannedAt)
	}
}

func TestScannerRequiredOutsideDev(t *testing.T) {
	env := map[string]string{"S3_ENDPOINT": "s3.example.invalid", "S3_BUCKET": "b", "S3_ACCESS_KEY": "a",
		"S3_SECRET_KEY": "s", "DOCS_KEYS": keySpec("k1")}
	if _, err := kyb.FromEnv(context.Background(), nil, func(k string) string { return env[k] }); err == nil {
		t.Error("started without CLAMAV_ADDR outside dev")
	}
	env["APP_ENV"] = "dev"
	if svc, err := kyb.FromEnv(context.Background(), nil, func(k string) string { return env[k] }); err != nil || svc.Scanner != nil {
		t.Errorf("dev without a scanner: %v", err)
	}
	env["CLAMAV_ADDR"] = "clamav:3310"
	if svc, err := kyb.FromEnv(context.Background(), nil, func(k string) string { return env[k] }); err != nil || svc.Scanner == nil {
		t.Errorf("with CLAMAV_ADDR: %v", err)
	}
}

// fakeClamd answers one INSTREAM with reply, after checking the stream it received.
func fakeClamd(t *testing.T, reply string, want []byte) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		cmd := make([]byte, len("zINSTREAM\x00"))
		if _, err := io.ReadFull(c, cmd); err != nil || string(cmd) != "zINSTREAM\x00" {
			t.Errorf("command %q: %v", cmd, err)
			return
		}
		var got []byte
		for {
			var n uint32
			if err := binary.Read(c, binary.BigEndian, &n); err != nil {
				t.Error(err)
				return
			}
			if n == 0 {
				break
			}
			chunk := make([]byte, n)
			if _, err := io.ReadFull(c, chunk); err != nil {
				t.Error(err)
				return
			}
			got = append(got, chunk...)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("clamd got %d bytes, want %d", len(got), len(want))
		}
		_, _ = c.Write([]byte(reply + "\x00"))
	}()
	return ln.Addr().String()
}

func TestClamAVProtocol(t *testing.T) {
	data := bytes.Repeat([]byte("document "), 20_000) // several chunks
	for reply, want := range map[string]string{
		"stream: OK":                         "",
		"stream: Eicar-Test-Signature FOUND": "Eicar-Test-Signature",
	} {
		c := &kyb.ClamAV{Addr: fakeClamd(t, reply, data), Timeout: 5 * time.Second}
		found, err := c.Scan(context.Background(), data)
		if err != nil || found != want {
			t.Errorf("%q: found %q, %v", reply, found, err)
		}
	}
	c := &kyb.ClamAV{Addr: fakeClamd(t, "INSTREAM size limit exceeded. ERROR", data), Timeout: 5 * time.Second}
	if _, err := c.Scan(context.Background(), data); !errors.Is(err, kyb.ErrScanUnavailable) {
		t.Errorf("clamd error: %v", err)
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close()
	if _, err := (&kyb.ClamAV{Addr: addr, Timeout: 2 * time.Second}).Scan(context.Background(), data); !errors.Is(err, kyb.ErrScanUnavailable) {
		t.Errorf("nothing listening: %v", err)
	}
}

// TestRealClamAV runs against a real clamd when TEST_CLAMAV_ADDR is set (see backend/dev-clamav.sh).
func TestRealClamAV(t *testing.T) {
	addr := os.Getenv("TEST_CLAMAV_ADDR")
	if addr == "" {
		t.Skip("TEST_CLAMAV_ADDR not set")
	}
	c := &kyb.ClamAV{Addr: addr}
	if found, err := c.Scan(context.Background(), kybtest.Photo(uuid.NewString())); err != nil || found != "" {
		t.Errorf("clean photo: %q, %v", found, err)
	}
	if found, err := c.Scan(context.Background(), []byte(kybtest.EICAR)); err != nil || found == "" {
		t.Errorf("EICAR: %q, %v", found, err)
	}
}
