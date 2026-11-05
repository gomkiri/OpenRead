package auth_test

import (
	"database/sql"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"openread/internal/auth"
	"openread/internal/db"
)

// newAppDB opens a fresh application database with the embedded schema.
func newAppDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("open app db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestHashPassword(t *testing.T) {
	hash, err := auth.HashPassword("s3cret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "s3cret" {
		t.Fatal("hash must not equal plaintext")
	}
	if !auth.CheckPassword(hash, "s3cret") {
		t.Fatal("CheckPassword should accept the correct password")
	}
	if auth.CheckPassword(hash, "wrong") {
		t.Fatal("CheckPassword should reject a wrong password")
	}
}

func TestHashPasswordRejectsEmpty(t *testing.T) {
	if _, err := auth.HashPassword(""); err == nil {
		t.Fatal("expected error for empty password")
	}
}

func TestAdminSetupAndRoleIsolation(t *testing.T) {
	appDB := newAppDB(t)

	// SetupAdmin 成功 → Login 成功 → Authenticate 返回 role=="admin"
	adminToken, err := auth.SetupAdmin(appDB, "owner", "adminpass")
	if err != nil {
		t.Fatalf("SetupAdmin: %v", err)
	}
	if adminToken == "" {
		t.Fatal("SetupAdmin returned an empty token")
	}

	admin, err := auth.Authenticate(appDB, adminToken)
	if err != nil {
		t.Fatalf("Authenticate admin token: %v", err)
	}
	if admin.Role != "admin" {
		t.Fatalf("role = %q, want admin", admin.Role)
	}
	if admin.Username != "owner" {
		t.Fatalf("username = %q, want owner", admin.Username)
	}

	loginToken, err := auth.Login(appDB, "owner", "adminpass")
	if err != nil {
		t.Fatalf("Login admin: %v", err)
	}
	loggedIn, err := auth.Authenticate(appDB, loginToken)
	if err != nil {
		t.Fatalf("Authenticate login token: %v", err)
	}
	if loggedIn.Role != "admin" {
		t.Fatalf("login role = %q, want admin", loggedIn.Role)
	}

	// 再次 SetupAdmin 应失败（已有用户）
	if _, err := auth.SetupAdmin(appDB, "other", "otherpass"); err == nil {
		t.Fatal("second SetupAdmin should fail when users exist")
	}

	// CreateUser(reader) 后 Login，Authenticate 返回 role=="reader"
	if err := auth.CreateUser(appDB, "reader1", "readerpass", "reader"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	readerToken, err := auth.Login(appDB, "reader1", "readerpass")
	if err != nil {
		t.Fatalf("Login reader: %v", err)
	}
	reader, err := auth.Authenticate(appDB, readerToken)
	if err != nil {
		t.Fatalf("Authenticate reader token: %v", err)
	}
	if reader.Role != "reader" {
		t.Fatalf("role = %q, want reader", reader.Role)
	}
}

func TestLoginWrongPasswordFails(t *testing.T) {
	appDB := newAppDB(t)
	if _, err := auth.SetupAdmin(appDB, "owner", "right"); err != nil {
		t.Fatalf("SetupAdmin: %v", err)
	}
	if _, err := auth.Login(appDB, "owner", "wrong"); err == nil {
		t.Fatal("expected error for wrong password")
	}
}

func TestLoginUnknownUserFails(t *testing.T) {
	appDB := newAppDB(t)
	if _, err := auth.Login(appDB, "ghost", "whatever"); err == nil {
		t.Fatal("expected error for nonexistent username")
	}
}

func TestCreateUserDuplicateFails(t *testing.T) {
	appDB := newAppDB(t)
	if err := auth.CreateUser(appDB, "dup", "pw", "reader"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if err := auth.CreateUser(appDB, "dup", "pw2", "reader"); err == nil {
		t.Fatal("expected error for duplicate username")
	}
}

func TestCreateUserRejectsBadRole(t *testing.T) {
	appDB := newAppDB(t)
	if err := auth.CreateUser(appDB, "bad", "pw", "root"); err == nil {
		t.Fatal("expected error for invalid role")
	}
}

func TestAuthenticateRejectsUnknownToken(t *testing.T) {
	appDB := newAppDB(t)
	if _, err := auth.Authenticate(appDB, "deadbeef"); err == nil {
		t.Fatal("expected error for unknown token")
	}
}

func TestAuthenticateRejectsExpiredToken(t *testing.T) {
	appDB := newAppDB(t)
	if _, err := auth.SetupAdmin(appDB, "owner", "pass"); err != nil {
		t.Fatalf("SetupAdmin: %v", err)
	}

	expired := "expiredtoken"
	if _, err := appDB.Exec(
		`INSERT INTO sessions(token, user_id, expires_at)
		 SELECT ?, id, ? FROM users WHERE username = ?`,
		expired, strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10), "owner",
	); err != nil {
		t.Fatalf("insert expired session: %v", err)
	}

	if _, err := auth.Authenticate(appDB, expired); err == nil {
		t.Fatal("expected error for expired token")
	}
}
