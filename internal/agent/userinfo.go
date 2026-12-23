package agent

import (
	"os"
	"os/user"
	"strconv"
)

// currentUserLookup é o lookup real, indireto para testar a falha do
// user.Current() (Termux sem $USER e sem base de usuários acessível).
var currentUserLookup = func() (*user.User, error) { return user.Current() }

// currentUser nunca retorna nil. Usa user.Current(); se falhar (ex.: Termux
// sem $USER), recorre a $USER, $LOGNAME, uid e $HOME.
func currentUser() *user.User {
	u, err := currentUserLookup()
	if err == nil && u != nil && u.Username != "" {
		return u
	}
	uid := strconv.Itoa(os.Getuid())
	home, _ := os.UserHomeDir()
	if home == "" {
		home = os.Getenv("HOME")
	}
	name := os.Getenv("USER")
	if name == "" {
		name = os.Getenv("LOGNAME")
	}
	if name == "" {
		name = "u" + uid
	}
	return &user.User{Uid: uid, Gid: strconv.Itoa(os.Getgid()), Username: name, HomeDir: home}
}
