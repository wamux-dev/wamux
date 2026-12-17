package rbac

import (
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func testService(t *testing.T) *Service {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/rbac.db"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&User{}, &Token{}); err != nil {
		t.Fatal(err)
	}
	return NewService(db)
}

func TestUsersAndScopedTokens(t *testing.T) {
	svc := testService(t)

	user, err := svc.CreateUser("Alice", "alice@example.com", RoleOperator)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if _, err := svc.CreateUser("Bad", "", "root"); err != ErrInvalidRole {
		t.Fatalf("invalid role err = %v", err)
	}

	raw, view, err := svc.CreateToken(user.ID, "ci", []string{"inst-1", "inst-2"}, nil)
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	if len(raw) <= len(TokenPrefix) || view.TokenPrefix == "" || !view.Active {
		t.Fatalf("unexpected token/view: raw len=%d view=%+v", len(raw), view)
	}
	if len(view.InstanceIDs) != 2 || view.UserName != "Alice" || view.UserRole != RoleOperator {
		t.Fatalf("view = %+v", view)
	}

	p, err := svc.ResolveToken(raw)
	if err != nil {
		t.Fatalf("ResolveToken: %v", err)
	}
	if p.Role != RoleOperator || p.ReadOnly || !p.CanAccessInstance("inst-1") || p.CanAccessInstance("inst-3") {
		t.Fatalf("principal = %+v", p)
	}
	if _, err := svc.ResolveToken("wmx_not-a-token"); err == nil {
		t.Fatal("garbage token accepted")
	}

	if err := svc.RevokeToken(view.ID); err != nil {
		t.Fatalf("RevokeToken: %v", err)
	}
	if _, err := svc.ResolveToken(raw); err == nil {
		t.Fatal("revoked token accepted")
	}
	if err := svc.RevokeToken(view.ID); err != ErrNotFound {
		t.Fatalf("second revoke err = %v", err)
	}
}

func TestViewerReadOnlyAndExpiry(t *testing.T) {
	svc := testService(t)
	viewer, err := svc.CreateUser("Vera", "", RoleViewer)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := svc.CreateToken(viewer.ID, "readonly", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.ResolveToken(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !p.ReadOnly || !p.CanAccessInstance("anything") {
		t.Fatalf("viewer principal = %+v", p)
	}

	past := time.Now().Add(-time.Minute)
	rawExp, _, err := svc.CreateToken(viewer.ID, "expired", nil, &past)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResolveToken(rawExp); err == nil {
		t.Fatal("expired token accepted")
	}

	// Deleting a user revokes their tokens.
	if err := svc.DeleteUser(viewer.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResolveToken(raw); err == nil {
		t.Fatal("token survived user deletion")
	}
	if err := svc.DeleteUser(viewer.ID); err != ErrNotFound {
		t.Fatalf("second delete err = %v", err)
	}
}

func TestPasswordLoginIssuesSessionToken(t *testing.T) {
	svc := testService(t)
	if _, err := svc.CreateUserWithPassword("Admin", "Admin@Example.com", RoleAdmin, "short"); err == nil {
		t.Fatal("short password accepted")
	}
	u, err := svc.CreateUserWithPassword("Admin", "Admin@Example.com", RoleAdmin, "secret-pass-1")
	if err != nil {
		t.Fatalf("CreateUserWithPassword: %v", err)
	}
	raw, view, err := svc.Login("admin@example.com", "secret-pass-1")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if view.UserRole != RoleAdmin || view.Name != "login" || view.ExpiresAt == nil {
		t.Fatalf("login view = %+v", view)
	}
	p, err := svc.ResolveToken(raw)
	if err != nil || !p.IsAdmin() || p.UserID != u.ID {
		t.Fatalf("session token resolve = %+v err=%v", p, err)
	}
	if _, _, err := svc.Login("admin@example.com", "wrong-pass"); err == nil {
		t.Fatal("wrong password accepted")
	}
	if err := svc.SetPassword(u.ID, "new-secret-2"); err != nil {
		t.Fatalf("SetPassword: %v", err)
	}
	if _, _, err := svc.Login("admin@example.com", "secret-pass-1"); err == nil {
		t.Fatal("old password still works")
	}
	if _, _, err := svc.Login("admin@example.com", "new-secret-2"); err != nil {
		t.Fatalf("new password rejected: %v", err)
	}
}
