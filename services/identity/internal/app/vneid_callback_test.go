package app_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/eventflow/eventflow/services/identity/internal/app"
	"github.com/eventflow/eventflow/services/identity/internal/domain"
	"github.com/redis/go-redis/v9"
)

// fakeRedisServer la server RESP toi thieu: ghi lai moi lenh PUBLISH va tra so subscriber.
// Dung thay Redis that de kiem hanh vi pub/sub cua VNeID ma khong them phu thuoc.
type fakeRedisServer struct {
	mu       sync.Mutex
	channels []string
	payloads []string
	failPub  bool
}

func startFakeRedis(t *testing.T) (*fakeRedisServer, *redis.Client) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &fakeRedisServer{}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go srv.serve(conn)
		}
	}()
	client := redis.NewClient(&redis.Options{Addr: ln.Addr().String(), MaxRetries: -1, Protocol: 2, DisableIdentity: true})
	t.Cleanup(func() { _ = client.Close(); _ = ln.Close() })
	return srv, client
}

func (s *fakeRedisServer) serve(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	for {
		line, err := r.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "*") {
			return
		}
		n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
		args := make([]string, 0, n)
		for i := 0; i < n; i++ {
			if _, err := r.ReadString('\n'); err != nil { // $len
				return
			}
			arg, err := r.ReadString('\n')
			if err != nil {
				return
			}
			args = append(args, strings.TrimRight(arg, "\r\n"))
		}
		switch strings.ToUpper(args[0]) {
		case "PUBLISH":
			s.mu.Lock()
			fail := s.failPub
			s.channels = append(s.channels, args[1])
			s.payloads = append(s.payloads, args[2])
			s.mu.Unlock()
			if fail {
				_, _ = conn.Write([]byte("-ERR publish refused\r\n"))
			} else {
				_, _ = conn.Write([]byte(":1\r\n"))
			}
		case "HELLO":
			// Ep client lui ve RESP2 nhu server Redis cu.
			_, _ = conn.Write([]byte("-ERR unknown command 'HELLO'\r\n"))
		default:
			_, _ = conn.Write([]byte("+OK\r\n"))
		}
	}
}

func TestVNeIDUseCase_HandleCallback(t *testing.T) {
	ctx := context.Background()
	in := app.VNeIDCallbackInput{SessionID: "sess-1", CCCDNumber: "012345678901", FullName: "Nguyen Van A", Dob: "2000-01-01"}

	t.Run("thieu session_id hoac cccd bi tu choi", func(t *testing.T) {
		for _, bad := range []app.VNeIDCallbackInput{
			{CCCDNumber: "012345678901"},
			{SessionID: "sess-1"},
		} {
			uc := app.NewVNeIDUseCase(newFakeRepo(), nil, &fakeTokenGen{})
			if err := uc.HandleCallback(ctx, bad); err == nil {
				t.Errorf("payload %+v phai bi tu choi", bad)
			}
		}
	})

	t.Run("cccd moi tao tai khoan buyer da xac thuc va phat token qua kenh theo session", func(t *testing.T) {
		srv, rc := startFakeRedis(t)
		repo := newFakeRepo()
		uc := app.NewVNeIDUseCase(repo, rc, &fakeTokenGen{token: "acc"})

		if err := uc.HandleCallback(ctx, in); err != nil {
			t.Fatal(err)
		}
		saved, ok := repo.identities["012345678901@vneid.mock"]
		if !ok {
			t.Fatal("chua tao identity cho CCCD moi")
		}
		if saved.Role != domain.RoleBuyer {
			t.Errorf("role = %q, muon buyer", saved.Role)
		}
		if saved.OtpVerifiedAt == nil {
			t.Error("VNeID la dinh danh quoc gia: tai khoan phai duoc coi la da xac thuc")
		}

		srv.mu.Lock()
		defer srv.mu.Unlock()
		if len(srv.channels) != 1 || srv.channels[0] != "vneid_session:sess-1" {
			t.Fatalf("kenh pub/sub = %v", srv.channels)
		}
		var msg struct {
			Status       string            `json:"status"`
			Token        string            `json:"token"`
			RefreshToken string            `json:"refresh_token"`
			User         map[string]string `json:"user"`
		}
		if err := json.Unmarshal([]byte(srv.payloads[0]), &msg); err != nil {
			t.Fatal(err)
		}
		if msg.Status != "success" || msg.Token != "acc" || msg.RefreshToken != "refresh-acc" {
			t.Errorf("payload = %+v", msg)
		}
		if msg.User["full_name"] != in.FullName || msg.User["cccd"] != in.CCCDNumber {
			t.Errorf("user = %+v", msg.User)
		}
	})

	t.Run("cccd da co thi dung lai identity, khong tao them", func(t *testing.T) {
		_, rc := startFakeRedis(t)
		repo := newFakeRepo()
		repo.saveErr = errors.New("khong duoc goi Save khi identity da ton tai")
		email := "012345678901@vneid.mock"
		repo.identities[email] = &domain.Identity{Email: &email, Role: domain.RoleOrganizer}
		uc := app.NewVNeIDUseCase(repo, rc, &fakeTokenGen{token: "acc"})

		if err := uc.HandleCallback(ctx, in); err != nil {
			t.Fatal(err)
		}
		if repo.identities[email].Role != domain.RoleOrganizer {
			t.Error("identity cu bi ghi de")
		}
	})

	t.Run("loi tim identity khac NotFound duoc tra ve, khong pub", func(t *testing.T) {
		srv, rc := startFakeRedis(t)
		repo := newFakeRepo()
		repo.findErr = errors.New("db down")
		uc := app.NewVNeIDUseCase(repo, rc, &fakeTokenGen{token: "acc"})
		if err := uc.HandleCallback(ctx, in); err == nil || err.Error() != "db down" {
			t.Fatalf("nhan %v", err)
		}
		if len(srv.channels) != 0 {
			t.Error("khong duoc pub token khi loi")
		}
	})

	t.Run("loi luu identity moi duoc tra ve", func(t *testing.T) {
		_, rc := startFakeRedis(t)
		repo := newFakeRepo()
		repo.saveErr = errors.New("save failed")
		uc := app.NewVNeIDUseCase(repo, rc, &fakeTokenGen{token: "acc"})
		if err := uc.HandleCallback(ctx, in); err == nil || err.Error() != "save failed" {
			t.Fatalf("nhan %v", err)
		}
	})

	t.Run("loi sinh token thi khong pub", func(t *testing.T) {
		srv, rc := startFakeRedis(t)
		uc := app.NewVNeIDUseCase(newFakeRepo(), rc, &fakeTokenGen{err: errors.New("token fail")})
		if err := uc.HandleCallback(ctx, in); err == nil || err.Error() != "token fail" {
			t.Fatalf("nhan %v", err)
		}
		if len(srv.channels) != 0 {
			t.Error("khong duoc pub khi chua co token")
		}
	})

	t.Run("loi redis publish duoc tra ve", func(t *testing.T) {
		srv, rc := startFakeRedis(t)
		srv.failPub = true
		uc := app.NewVNeIDUseCase(newFakeRepo(), rc, &fakeTokenGen{token: "acc"})
		if err := uc.HandleCallback(ctx, in); err == nil {
			t.Fatal("loi publish phai duoc bao de frontend khong cho mai")
		}
	})
}
