// Package auth implements password hashing and session-based authentication
// for the two application roles: admin and reader.
package auth

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// User identifies an authenticated user.
type User struct {
	ID       int64
	Username string
	Role     string
}

// sessionTTL is how long a session token stays valid.
const sessionTTL = 30 * 24 * time.Hour

// HashPassword returns the bcrypt hash of pw. Empty passwords are rejected.
func HashPassword(pw string) (string, error) {
	if pw == "" {
		return "", errors.New("auth: empty password")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

// CheckPassword reports whether pw matches the bcrypt hash.
func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// SetupAdmin creates the initial admin user and returns a fresh session token.
// It succeeds only while the users table is empty; otherwise it returns an
// error rather than creating or overwriting an admin.
func SetupAdmin(db *sql.DB, username, password string) (string, error) {
	count, err := UsersCount(db)
	if err != nil {
		return "", err
	}
	if count > 0 {
		return "", errors.New("auth: admin already exists")
	}

	if err := CreateUser(db, username, password, "admin"); err != nil {
		return "", err
	}

	var id int64
	if err := db.QueryRow(`SELECT id FROM users WHERE username = ?`, username).Scan(&id); err != nil {
		return "", fmt.Errorf("auth: find admin: %w", err)
	}
	return newSession(db, id)
}

// Login verifies username/password and returns a fresh session token. A wrong
// password and a nonexistent username both return the same error so callers
// cannot tell which failed.
func Login(db *sql.DB, username, password string) (string, error) {
	var id int64
	var hash string
	err := db.QueryRow(`SELECT id, password_hash FROM users WHERE username = ?`, username).Scan(&id, &hash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", errors.New("auth: invalid username or password")
		}
		return "", fmt.Errorf("auth: query user: %w", err)
	}
	if !CheckPassword(hash, password) {
		return "", errors.New("auth: invalid username or password")
	}
	return newSession(db, id)
}

// CreateUser inserts a new user with the given role. Invalid roles and
// duplicate usernames are rejected.
func CreateUser(db *sql.DB, username, password, role string) error {
	if role != "admin" && role != "reader" {
		return fmt.Errorf("auth: invalid role %q", role)
	}
	if username == "" {
		return errors.New("auth: empty username")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	if _, err := db.Exec(
		`INSERT INTO users(username, password_hash, role) VALUES(?, ?, ?)`,
		username, hash, role,
	); err != nil {
		return fmt.Errorf("auth: create user: %w", err)
	}
	return nil
}

// UsersCount returns the number of user rows. It is the single source of
// truth for "does this deployment still need its first administrator?" —
// SetupAdmin and the setup-status endpoint both ask this question.
func UsersCount(db *sql.DB) (int, error) {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return n, nil
}

// Errors returned by DeleteUser.
var (
	ErrDeleteSelf      = errors.New("auth: cannot delete your own account")
	ErrDeleteLastAdmin = errors.New("auth: cannot delete the last administrator")
)

// DeleteUser removes the user with the given id. actorID is the id of the
// administrator performing the deletion.
//
// It refuses to delete the actor's own account, and refuses to delete the
// last administrator.
//
// The self-delete rule is a pure comparison of the session id, so it cannot
// be raced. The last-administrator rule is enforced by the single conditional
// DELETE below, so it cannot be raced either: SQLite holds the write lock for
// the duration of the statement, so the COUNT subquery is evaluated against
// committed state and two admins deleting each other cannot both succeed.
//
// It returns sql.ErrNoRows when the target does not exist.
//
// The serialization guarantee is pinned by TestDeleteUserMutualDeleteIsSerialized
// in auth_test.go.
func DeleteUser(db *sql.DB, actorID, targetID int64) error {
	if actorID == targetID {
		return ErrDeleteSelf
	}
	res, err := db.Exec(`
		DELETE FROM users
		 WHERE id = ?
		   AND (role <> 'admin' OR (SELECT COUNT(*) FROM users WHERE role = 'admin') > 1)`,
		targetID)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	if n == 0 {
		// The row survived: either it does not exist, or deleting it would
		// have removed the last administrator. Distinguish for the caller.
		var exists int
		if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE id = ?`, targetID).Scan(&exists); err != nil {
			return fmt.Errorf("delete user: %w", err)
		}
		if exists == 0 {
			return sql.ErrNoRows
		}
		return ErrDeleteLastAdmin
	}
	return nil
}

// Authenticate resolves a session token to its user, rejecting unknown or
// expired tokens.
func Authenticate(db *sql.DB, token string) (User, error) {
	var u User
	var expiresStr string
	err := db.QueryRow(`
		SELECT u.id, u.username, u.role, s.expires_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token = ?`, token).Scan(&u.ID, &u.Username, &u.Role, &expiresStr)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, errors.New("auth: invalid token")
		}
		return User{}, fmt.Errorf("auth: authenticate: %w", err)
	}

	expires, err := strconv.ParseInt(expiresStr, 10, 64)
	if err != nil {
		return User{}, fmt.Errorf("auth: parse expiry: %w", err)
	}
	if expires <= time.Now().Unix() {
		return User{}, errors.New("auth: token expired")
	}
	return u, nil
}

// newSession creates and stores a session row for the user, returning its
// token. The token is 32 random bytes hex-encoded, and expires_at is stored as
// decimal Unix seconds.
func newSession(db *sql.DB, userID int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("auth: generate token: %w", err)
	}
	token := hex.EncodeToString(b)
	expires := strconv.FormatInt(time.Now().Add(sessionTTL).Unix(), 10)
	if _, err := db.Exec(
		`INSERT INTO sessions(token, user_id, expires_at) VALUES(?, ?, ?)`,
		token, userID, expires,
	); err != nil {
		return "", fmt.Errorf("auth: create session: %w", err)
	}
	return token, nil
}
