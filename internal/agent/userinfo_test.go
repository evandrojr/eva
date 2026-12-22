package agent

import (
	"errors"
	"os/user"
	"testing"
)

func TestCurrentUserNeverNil(t *testing.T) {
	t.Setenv("USER", "")
	t.Setenv("LOGNAME", "")
	t.Setenv("HOME", "")
	u := currentUser()
	if u == nil || u.Username == "" {
		t.Fatalf("currentUser() = %+v, want non-nil with Username", u)
	}
}

// TestCurrentUserFallsBackWhenLookupFails simula o Termux: user.Current()
// retorna (nil, erro) e não há $USER/$LOGNAME confiáveis.
func TestCurrentUserFallsBackWhenLookupFails(t *testing.T) {
	orig := currentUserLookup
	t.Cleanup(func() { currentUserLookup = orig })
	currentUserLookup = func() (*user.User, error) { return nil, errors.New("simulated: no user database") }
	t.Setenv("USER", "zete")
	t.Setenv("LOGNAME", "zete")
	t.Setenv("HOME", "/home/zete")

	u := currentUser()
	if u == nil {
		t.Fatal("currentUser() = nil; a falha do lookup não pode deixar nil")
	}
	if u.Username != "zete" || u.HomeDir != "/home/zete" {
		t.Errorf("currentUser() = %+v; quero fallback USER/HOME (zete, /home/zete)", u)
	}
	if u.Uid == "" || u.Gid == "" {
		t.Errorf("currentUser() sem uid/gid: %+v", u)
	}
}

// TestCurrentUserFallsBackWhenUserNil cobre (nil, nil), também possível do
// user.Current() em certos builds.
func TestCurrentUserFallsBackWhenUserNil(t *testing.T) {
	orig := currentUserLookup
	t.Cleanup(func() { currentUserLookup = orig })
	currentUserLookup = func() (*user.User, error) { return nil, nil }
	t.Setenv("USER", "")
	t.Setenv("LOGNAME", "")
	t.Setenv("HOME", "")

	u := currentUser()
	if u == nil || u.Username == "" {
		t.Fatalf("currentUser() = %+v; quero fallback não-nil", u)
	}
}

// TestCurrentUserUsesLookupConfiavel garante que, quando o lookup funciona,
// o usuário real é devolvido sem fallback.
func TestCurrentUserUsesLookupConfiavel(t *testing.T) {
	orig := currentUserLookup
	t.Cleanup(func() { currentUserLookup = orig })
	want := &user.User{Uid: "1000", Gid: "1000", Username: "real", HomeDir: "/home/real"}
	currentUserLookup = func() (*user.User, error) { return want, nil }
	if got := currentUser(); got != want {
		t.Errorf("currentUser() = %+v; quero o usuário do lookup (%+v)", got, want)
	}
}
