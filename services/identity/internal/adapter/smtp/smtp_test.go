package smtp_test

import (
	"bufio"
	"context"
	"io"
	"mime/quotedprintable"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/eventflow/eventflow/services/identity/internal/adapter/smtp"
)

// fakeSMTP la server SMTP toi thieu trong tien trinh: ghi lai envelope va noi dung thu.
type fakeSMTP struct {
	ln       net.Listener
	rcpt     []string
	from     string
	data     string
	done     chan struct{}
	rejectTo bool
}

func startFakeSMTP(t *testing.T, rejectTo bool) *fakeSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{ln: ln, done: make(chan struct{}), rejectTo: rejectTo}
	t.Cleanup(func() { _ = ln.Close() })
	go f.serve()
	return f
}

func (f *fakeSMTP) port() int { return f.ln.Addr().(*net.TCPAddr).Port }

func (f *fakeSMTP) serve() {
	defer close(f.done)
	conn, err := f.ln.Accept()
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(conn)
	w := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
	w("220 fake ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			w("250-fake")
			w("250 AUTH PLAIN")
		case strings.HasPrefix(cmd, "AUTH"):
			w("235 ok")
		case strings.HasPrefix(cmd, "MAIL FROM"):
			f.from = strings.TrimSpace(line)
			w("250 ok")
		case strings.HasPrefix(cmd, "RCPT TO"):
			if f.rejectTo {
				w("550 no such user")
				continue
			}
			f.rcpt = append(f.rcpt, strings.TrimSpace(line))
			w("250 ok")
		case cmd == "DATA":
			w("354 go")
			var sb strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				sb.WriteString(l)
			}
			f.data = sb.String()
			w("250 queued")
		case cmd == "QUIT":
			w("221 bye")
			return
		default:
			w("250 ok")
		}
	}
}

func TestSendOTP_GuiThuHTMLChuaMaOTP(t *testing.T) {
	f := startFakeSMTP(t, false)
	n := smtp.NewSMTPNotifier("127.0.0.1", f.port(), "sender@eventflow.test", "pw", "EventFlow")
	if err := n.SendOTP(context.Background(), "buyer@example.com", "482913"); err != nil {
		t.Fatal(err)
	}
	<-f.done

	if !strings.Contains(f.from, "sender@eventflow.test") {
		t.Fatalf("MAIL FROM = %q", f.from)
	}
	if len(f.rcpt) != 1 || !strings.Contains(f.rcpt[0], "buyer@example.com") {
		t.Fatalf("RCPT = %v", f.rcpt)
	}
	for _, want := range []string{"From: ", "EventFlow <sender@eventflow.test>", "To: buyer@example.com", "text/html"} {
		if !strings.Contains(f.data, want) {
			t.Fatalf("thu thieu %q:\n%s", want, f.data)
		}
	}
	// Tieu de Unicode duoc ma hoa; than thu (quoted-printable) phai chua dung ma OTP.
	body, _ := io.ReadAll(quotedprintable.NewReader(strings.NewReader(f.data[strings.Index(f.data, "\r\n\r\n")+4:])))
	if !strings.Contains(string(body), "<strong") || !strings.Contains(string(body), "482913") {
		t.Fatalf("than thu khong co OTP:\n%s", body)
	}
}

func TestSendOTP_KhongCoUserDungDiaChiMacDinh(t *testing.T) {
	f := startFakeSMTP(t, false)
	n := smtp.NewSMTPNotifier("127.0.0.1", f.port(), "", "", "EventFlow")
	if err := n.SendOTP(context.Background(), "buyer@example.com", "111222"); err != nil {
		t.Fatal(err)
	}
	<-f.done
	if !strings.Contains(f.data, "EventFlow <no-reply@eventflow.local>") {
		t.Fatalf("thieu dia chi gui mac dinh:\n%s", f.data)
	}
}

func TestSendOTP_LoiMang(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close() // khong ai lang nghe
	n := smtp.NewSMTPNotifier("127.0.0.1", port, "u", "p", "EventFlow")
	if err := n.SendOTP(context.Background(), "a@b.c", "1"); err == nil {
		t.Fatal("khong ket noi duoc phai tra loi")
	}
}

func TestSendOTP_ServerTuChoiNguoiNhan(t *testing.T) {
	f := startFakeSMTP(t, true)
	n := smtp.NewSMTPNotifier("127.0.0.1", f.port(), "u@x.test", "p", "EventFlow")
	if err := n.SendOTP(context.Background(), "ghost@example.com", "1"); err == nil {
		t.Fatal("RCPT bi tu choi phai tra loi")
	}
}
