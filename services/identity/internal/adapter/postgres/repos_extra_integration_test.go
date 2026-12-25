//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/eventflow/eventflow/libs/go/pii"
	"github.com/eventflow/eventflow/libs/go/testx"
	"github.com/eventflow/eventflow/services/identity/internal/adapter/postgres"
	"github.com/eventflow/eventflow/services/identity/internal/domain"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

// closedDB tra ve *sql.DB da dong: moi truy van phai tra loi thay vi nuot loi.
func closedDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", testx.Postgres(t))
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	return db
}

func TestAuditRepo_LuuDongVaSinhID(t *testing.T) {
	db := openDB(t)
	repo := postgres.NewAuditRepo(db)
	ctx := context.Background()

	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	log := &domain.AuditLog{
		ActorType: "human", ActorID: "admin-1", Action: "role.grant", Subject: "identity:" + uuid.NewString(),
		Reason: "can quyen", Metadata: map[string]any{"role": "ORGANIZER"}, CreatedAt: at,
	}
	if err := repo.Save(ctx, log); err != nil || log.ID == 0 {
		t.Fatalf("Save: id=%d err=%v", log.ID, err)
	}
	var actor sql.NullString
	var reason, meta string
	var created time.Time
	if err := db.QueryRow(`SELECT actor_id, reason, metadata::text, created_at FROM audit_logs WHERE id=$1`, log.ID).
		Scan(&actor, &reason, &meta, &created); err != nil {
		t.Fatal(err)
	}
	if !actor.Valid || actor.String != "admin-1" || reason != "can quyen" || !created.Equal(at) {
		t.Fatalf("dong luu sai: %v %q %v", actor, reason, created)
	}
	if meta != `{"role": "ORGANIZER"}` {
		t.Fatalf("metadata = %s", meta)
	}
}

func TestAuditRepo_ActorRongLaNullVaThoiGianMacDinh(t *testing.T) {
	db := openDB(t)
	repo := postgres.NewAuditRepo(db)
	before := time.Now().Add(-time.Minute)
	// Metadata khong marshal duoc (channel) -> rơi ve "{}" thay vi mat ban ghi audit.
	log := &domain.AuditLog{ActorType: "system", Action: "job.run", Subject: "cron", Metadata: map[string]any{"bad": make(chan int)}}
	if err := repo.Save(context.Background(), log); err != nil {
		t.Fatal(err)
	}
	var actor sql.NullString
	var meta string
	var created time.Time
	if err := db.QueryRow(`SELECT actor_id, metadata::text, created_at FROM audit_logs WHERE id=$1`, log.ID).Scan(&actor, &meta, &created); err != nil {
		t.Fatal(err)
	}
	if actor.Valid {
		t.Fatalf("actor_id phai NULL, nhan %q", actor.String)
	}
	if meta != "{}" {
		t.Fatalf("metadata loi phai la {}, nhan %s", meta)
	}
	if created.Before(before) {
		t.Fatalf("created_at mac dinh phai la bay gio, nhan %v", created)
	}
	if err := postgres.NewAuditRepo(closedDB(t)).Save(context.Background(), log); err == nil {
		t.Fatal("DB dong phai tra loi")
	}
}

func TestIdentityRepo_LuuTimVaDoiMatKhau(t *testing.T) {
	db := openDB(t)
	repo := postgres.NewIdentityRepo(db, protector(t))
	ctx := context.Background()

	phone, _ := pii.NormalizePhoneVN(uniquePhone())
	email := uuid.NewString() + "@test.local"
	id := &domain.Identity{ID: uuid.New(), Email: &email, Phone: &phone, PasswordHash: "h1", Role: domain.RoleBuyer, CreatedAt: time.Now()}
	if err := repo.Save(ctx, id); err != nil {
		t.Fatal(err)
	}
	if id.PhoneHash == nil || len(*id.PhoneHash) != 64 {
		t.Fatalf("Save phai gan PhoneHash HMAC, nhan %v", id.PhoneHash)
	}

	// Trung email -> ErrIdentityExists.
	dup := &domain.Identity{ID: uuid.New(), Email: id.Email, PasswordHash: "x", Role: domain.RoleBuyer, CreatedAt: time.Now()}
	if err := repo.Save(ctx, dup); !errors.Is(err, domain.ErrIdentityExists) {
		t.Fatalf("trung email phai ErrIdentityExists, nhan %v", err)
	}

	byEmail, err := repo.FindByEmailOrPhone(ctx, *id.Email)
	if err != nil || byEmail.ID != id.ID {
		t.Fatalf("tim theo email: %v %v", byEmail, err)
	}
	byPhone, err := repo.FindByEmailOrPhone(ctx, phone)
	if err != nil || byPhone.ID != id.ID {
		t.Fatalf("tim theo so dien thoai: %v %v", byPhone, err)
	}
	byID, err := repo.FindByID(ctx, id.ID)
	if err != nil || *byID.Email != *id.Email || byID.Role != domain.RoleBuyer {
		t.Fatalf("FindByID: %v %v", byID, err)
	}
	if _, err := repo.FindByID(ctx, uuid.New()); !errors.Is(err, domain.ErrIdentityNotFound) {
		t.Fatalf("khong co -> ErrIdentityNotFound, nhan %v", err)
	}
	if _, err := repo.FindByEmailOrPhone(ctx, "khong-ton-tai@test.local"); !errors.Is(err, domain.ErrIdentityNotFound) {
		t.Fatalf("khong co -> ErrIdentityNotFound, nhan %v", err)
	}

	if err := repo.UpdatePassword(ctx, id.ID, "h2"); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.FindByID(ctx, id.ID)
	if got.PasswordHash != "h2" {
		t.Fatalf("mat khau chua doi: %q", got.PasswordHash)
	}
}

func TestIdentityRepo_DBDongTraLoi(t *testing.T) {
	repo := postgres.NewIdentityRepo(closedDB(t), protector(t))
	ctx := context.Background()
	phone, email := uniquePhone(), "a@b.c"
	if err := repo.Save(ctx, &domain.Identity{ID: uuid.New(), Email: &email, Phone: &phone, Role: domain.RoleBuyer}); err == nil || errors.Is(err, domain.ErrIdentityExists) {
		t.Fatalf("Save: %v", err)
	}
	if _, err := repo.FindByID(ctx, uuid.New()); err == nil || errors.Is(err, domain.ErrIdentityNotFound) {
		t.Fatalf("FindByID: %v", err)
	}
	if err := repo.UpdatePassword(ctx, uuid.New(), "x"); err == nil {
		t.Fatal("UpdatePassword phai loi")
	}
	if _, _, err := repo.ProtectLegacyPhones(ctx); err == nil {
		t.Fatal("ProtectLegacyPhones phai loi")
	}
}

func TestIdentityRepo_ProtectLegacyPhones_SoKhongChuanHoaVaTrungSo(t *testing.T) {
	db := openDB(t)
	repo := postgres.NewIdentityRepo(db, protector(t))
	ctx := context.Background()

	// Dong cu: so tho dang "84..." va "09..." cung mot so -> dong sau bi bo qua (UNIQUE).
	n := uniquePhone() // 09xxxxxxxx
	intl := "84" + n[1:]
	oddID, a, b := seedLegacy(t, db, "ABC-khong-phai-so"), seedLegacy(t, db, intl), seedLegacy(t, db, n)
	_ = oddID
	done, skipped, err := repo.ProtectLegacyPhones(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if done < 2 || skipped < 1 {
		t.Fatalf("done=%d skipped=%d, muon done>=2 skipped>=1", done, skipped)
	}
	var cnt int
	_ = db.QueryRow(`SELECT count(*) FROM identities WHERE id = ANY($1) AND length(phone_hash) = 64`, pq.Array([]uuid.UUID{a, b})).Scan(&cnt)
	if cnt != 1 {
		t.Fatalf("dung mot trong hai dong trung so duoc bao ve, nhan %d", cnt)
	}
}

func seedLegacy(t *testing.T, db *sql.DB, rawPhone string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := db.Exec(`INSERT INTO identities (id, email, phone_hash, password_hash) VALUES ($1,$2,$3,'x')`,
		id, id.String()+"@legacy.local", rawPhone); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDeviceRepo_VaRefreshRepo_DBDongTraLoi(t *testing.T) {
	db := closedDB(t)
	ctx := context.Background()
	now := time.Now()
	if _, err := postgres.NewDeviceRepo(db, protector(t)).Register(ctx, uuid.New(), "fp", "1.2.3.4", 5); err == nil {
		t.Fatal("Register phai loi")
	}
	rt := postgres.NewRefreshTokenRepo(db)
	tok := &domain.RefreshToken{ID: uuid.New(), IdentityID: uuid.New(), FamilyID: uuid.New(), TokenHash: "h", ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	if err := rt.Create(ctx, tok); err == nil {
		t.Fatal("Create phai loi")
	}
	if err := rt.SetDevice(ctx, tok.ID, uuid.New()); err == nil {
		t.Fatal("SetDevice phai loi")
	}
	if _, err := rt.Rotate(ctx, "h", tok, now); err == nil || errors.Is(err, domain.ErrRefreshTokenInvalid) {
		t.Fatalf("Rotate: %v", err)
	}
	if err := rt.RevokeFamilyByHash(ctx, "h", "x", now); err == nil {
		t.Fatal("RevokeFamilyByHash phai loi")
	}
	if err := rt.RevokeAllForIdentity(ctx, uuid.New(), "x", now); err == nil {
		t.Fatal("RevokeAllForIdentity phai loi")
	}
}

func TestRefreshTokenRepo_RotateTokenLaVaTaiSuDung(t *testing.T) {
	db := openDB(t)
	repo := postgres.NewRefreshTokenRepo(db)
	ctx := context.Background()
	now := time.Now()

	if _, err := repo.Rotate(ctx, "khong-co-hash", &domain.RefreshToken{ID: uuid.New()}, now); !errors.Is(err, domain.ErrRefreshTokenInvalid) {
		t.Fatalf("hash la phai ErrRefreshTokenInvalid, nhan %v", err)
	}

	identity := seedIdentity(t, db)
	family := uuid.New()
	first, raw := newToken(identity, family, now)
	if err := repo.Create(ctx, first); err != nil {
		t.Fatal(err)
	}
	second, _ := newToken(identity, family, now)
	if _, err := repo.Rotate(ctx, first.TokenHash, second, now); err != nil {
		t.Fatal(err)
	}
	_ = raw
	// Dung lai token cu: ErrRefreshTokenReused va ca ho bi thu hoi.
	third, _ := newToken(identity, family, now)
	if _, err := repo.Rotate(ctx, first.TokenHash, third, now); !errors.Is(err, domain.ErrRefreshTokenReused) {
		t.Fatalf("muon ErrRefreshTokenReused, nhan %v", err)
	}
	if n := liveInFamily(t, db, family); n != 0 {
		t.Fatalf("ho phai bi thu hoi het, con %d", n)
	}
	// Token moi trung hash voi token da co -> loi chen, khong phai "invalid".
	fresh, _ := newToken(identity, uuid.New(), now)
	if err := repo.Create(ctx, fresh); err != nil {
		t.Fatal(err)
	}
	clash, _ := newToken(identity, uuid.New(), now)
	clash.TokenHash = fresh.TokenHash
	if _, err := repo.Rotate(ctx, fresh.TokenHash, clash, now); err == nil || errors.Is(err, domain.ErrRefreshTokenInvalid) {
		t.Fatalf("trung hash token moi phai loi chen, nhan %v", err)
	}
}
