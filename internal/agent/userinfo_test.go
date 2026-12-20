package agent

import "testing"

func TestCurrentUserNeverNil(t *testing.T) {
	t.Setenv("USER", "")
	t.Setenv("LOGNAME", "")
	t.Setenv("HOME", "")
	u := currentUser()
	if u == nil || u.Username == "" {
		t.Fatalf("currentUser() = %+v, want non-nil with Username", u)
	}
}
