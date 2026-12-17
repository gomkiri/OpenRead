package auth_test

import (
	"context"
	"database/sql"
	"errors"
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

// createUser inserts a user with the given role and returns its id.
func createUser(t *testing.T, appDB *sql.DB, username, role string) int64 {
	t.Helper()
	if err := auth.CreateUser(appDB, username, "pw-"+username, role); err != nil {
		t.Fatalf("CreateUser %q: %v", username, err)
	}
	var id int64
	if err := appDB.QueryRow(`SELECT id FROM users WHERE username = ?`, username).Scan(&id); err != nil {
		t.Fatalf("find user %q: %v", username, err)
	}
	return id
}

// adminCount counts the administrator rows.
func adminCount(t *testing.T, appDB *sql.DB) int {
	t.Helper()
	var n int
	if err := appDB.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&n); err != nil {
		t.Fatalf("count admins: %v", err)
	}
	return n
}

// userRowExists reports whether the user row with the given id is still there.
func userRowExists(t *testing.T, appDB *sql.DB, id int64) bool {
	t.Helper()
	var n int
	if err := appDB.QueryRow(`SELECT COUNT(*) FROM users WHERE id = ?`, id).Scan(&n); err != nil {
		t.Fatalf("count user %d: %v", id, err)
	}
	return n > 0
}

func TestUsersCount(t *testing.T) {
	appDB := newAppDB(t)

	n, err := auth.UsersCount(appDB)
	if err != nil {
		t.Fatalf("UsersCount: %v", err)
	}
	if n != 0 {
		t.Errorf("UsersCount = %d, want 0 on an empty database", n)
	}

	createUser(t, appDB, "one", "reader")
	createUser(t, appDB, "two", "reader")

	n, err = auth.UsersCount(appDB)
	if err != nil {
		t.Fatalf("UsersCount: %v", err)
	}
	if n != 2 {
		t.Errorf("UsersCount = %d, want 2", n)
	}
}

// TestUsersCountAgreesWithSetupAdmin pins the rule both the setup endpoint
// and SetupAdmin rely on: the deployment needs its first administrator exactly
// while the users table is empty.
func TestUsersCountAgreesWithSetupAdmin(t *testing.T) {
	appDB := newAppDB(t)

	n, err := auth.UsersCount(appDB)
	if err != nil {
		t.Fatalf("UsersCount: %v", err)
	}
	if n != 0 {
		t.Fatalf("UsersCount = %d, want 0 on an empty database", n)
	}
	if _, err := auth.SetupAdmin(appDB, "owner", "ownerpass"); err != nil {
		t.Fatalf("SetupAdmin on an empty database: %v", err)
	}

	n, err = auth.UsersCount(appDB)
	if err != nil {
		t.Fatalf("UsersCount: %v", err)
	}
	if n != 1 {
		t.Errorf("UsersCount = %d, want 1 after the setup", n)
	}
	// While a user exists, SetupAdmin must refuse: the two must never
	// disagree about whether the deployment still needs its first admin.
	if _, err := auth.SetupAdmin(appDB, "other", "otherpass"); err == nil {
		t.Error("SetupAdmin must refuse while users exist")
	}
}

func TestDeleteUserRefusesSelf(t *testing.T) {
	appDB := newAppDB(t)
	adminID := createUser(t, appDB, "owner", "admin")

	err := auth.DeleteUser(appDB, adminID, adminID)
	if !errors.Is(err, auth.ErrDeleteSelf) {
		t.Fatalf("DeleteUser(self) error = %v, want ErrDeleteSelf", err)
	}
	if !userRowExists(t, appDB, adminID) {
		t.Error("the actor's own row must still exist")
	}
}

func TestDeleteUserRemovesReader(t *testing.T) {
	appDB := newAppDB(t)
	adminID := createUser(t, appDB, "owner", "admin")
	readerID := createUser(t, appDB, "reader1", "reader")

	if err := auth.DeleteUser(appDB, adminID, readerID); err != nil {
		t.Fatalf("DeleteUser(reader): %v", err)
	}
	if userRowExists(t, appDB, readerID) {
		t.Error("the reader row is still there after the delete")
	}
	if adminCount(t, appDB) != 1 {
		t.Errorf("admin count = %d, want 1", adminCount(t, appDB))
	}
}

func TestDeleteUserRemovesCoAdminWhileAnotherRemains(t *testing.T) {
	appDB := newAppDB(t)
	admin1 := createUser(t, appDB, "admin1", "admin")
	admin2 := createUser(t, appDB, "admin2", "admin")

	if err := auth.DeleteUser(appDB, admin1, admin2); err != nil {
		t.Fatalf("DeleteUser(co-admin): %v", err)
	}
	if userRowExists(t, appDB, admin2) {
		t.Error("the co-admin row is still there after the delete")
	}
	if n := adminCount(t, appDB); n != 1 {
		t.Errorf("admin count = %d, want 1", n)
	}
}

func TestDeleteUserRefusesLastAdmin(t *testing.T) {
	appDB := newAppDB(t)
	adminID := createUser(t, appDB, "owner", "admin")
	otherID := createUser(t, appDB, "other", "reader")

	err := auth.DeleteUser(appDB, otherID, adminID)
	if !errors.Is(err, auth.ErrDeleteLastAdmin) {
		t.Fatalf("DeleteUser(last admin) error = %v, want ErrDeleteLastAdmin", err)
	}
	if n := adminCount(t, appDB); n != 1 {
		t.Errorf("admin count = %d, want 1", n)
	}
	if !userRowExists(t, appDB, adminID) {
		t.Error("the last administrator's row must still exist")
	}
}

func TestDeleteUserUnknownTarget(t *testing.T) {
	appDB := newAppDB(t)
	adminID := createUser(t, appDB, "owner", "admin")

	err := auth.DeleteUser(appDB, adminID, 9999)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("DeleteUser(unknown) error = %v, want sql.ErrNoRows", err)
	}
}

// TestDeleteUserSerializedMutualDelete covers two admins deleting each other:
// once one of them is gone, the survivor is the last administrator and the
// second delete must be refused, so the deployment never loses every admin.
func TestDeleteUserSerializedMutualDelete(t *testing.T) {
	appDB := newAppDB(t)
	admin1 := createUser(t, appDB, "admin1", "admin")
	admin2 := createUser(t, appDB, "admin2", "admin")

	if err := auth.DeleteUser(appDB, admin1, admin2); err != nil {
		t.Fatalf("DeleteUser(admin2): %v", err)
	}
	if err := auth.DeleteUser(appDB, admin2, admin1); !errors.Is(err, auth.ErrDeleteLastAdmin) {
		t.Fatalf("DeleteUser(last admin) error = %v, want ErrDeleteLastAdmin", err)
	}
	if n := adminCount(t, appDB); n != 1 {
		t.Errorf("admin count = %d, want 1", n)
	}
	if !userRowExists(t, appDB, admin1) {
		t.Error("the remaining administrator's row must still exist")
	}
}

// TestDeleteUserMutualDeleteIsSerialized proves that two administrators
// cannot delete each other and leave the deployment without any administrator.
//
// The interleaving is controlled deterministically instead of by racing two
// goroutines: one connection holds SQLite's write lock and deletes one
// administrator, so the other delete is provably blocked; once the lock is
// released, the blocked statement must re-evaluate the administrator count
// against the committed state and refuse.
func TestDeleteUserMutualDeleteIsSerialized(t *testing.T) {
	appDB := newAppDB(t)
	adminA := createUser(t, appDB, "admin1", "admin")
	adminB := createUser(t, appDB, "admin2", "admin")

	ctx := context.Background()

	// Pin a dedicated connection and take SQLite's write lock.
	held, err := appDB.Conn(ctx)
	if err != nil {
		t.Fatalf("pin connection: %v", err)
	}
	defer held.Close()
	if _, err := held.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		t.Fatalf("begin immediate: %v", err)
	}
	// A deletes B while holding the lock: two administrators exist, so it is
	// allowed.
	if _, err := held.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, adminB); err != nil {
		t.Fatalf("delete admin2: %v", err)
	}

	// B's delete of A must block on the write lock.
	done := make(chan error, 1)
	go func() { done <- auth.DeleteUser(appDB, adminB, adminA) }()

	select {
	case err := <-done:
		t.Fatalf("B's delete did not block on the write lock (err=%v) — "+
			"the test cannot control the interleaving", err)
	case <-time.After(200 * time.Millisecond):
		// Still blocked, as required.
	}

	// Release the lock; B unblocks and re-evaluates against committed state.
	if _, err := held.ExecContext(ctx, `COMMIT`); err != nil {
		t.Fatalf("commit: %v", err)
	}

	if err := <-done; !errors.Is(err, auth.ErrDeleteLastAdmin) {
		t.Errorf("B's delete after A committed: err = %v, want ErrDeleteLastAdmin", err)
	}
	if n := adminCount(t, appDB); n != 1 {
		t.Errorf("admins = %d, want 1 — the mutual delete went through", n)
	}
}
