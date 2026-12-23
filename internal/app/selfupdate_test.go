package app

import (
	"errors"
	"io/fs"
	"syscall"
	"testing"

	"github.com/mgaliano-lab/rebirth-track-uploader/internal/state"
	"github.com/mgaliano-lab/rebirth-track-uploader/internal/update"
)

func TestBlockedByPolicy(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{&fs.PathError{Op: "fork/exec", Path: `C:\x\Setup.exe`, Err: syscall.Errno(4551)}, true},
		{&fs.PathError{Op: "fork/exec", Path: `C:\x\Setup.exe`, Err: syscall.Errno(1260)}, true},
		{errors.New(`fork/exec C:\x\Setup.exe: Una directiva de Control de aplicaciones bloqueó este archivo.`), true},
		{errors.New("fork/exec: Your organization used Application Control to block this file"), true},
		{&fs.PathError{Op: "fork/exec", Path: `C:\x\Setup.exe`, Err: syscall.Errno(2)}, false},
		{errors.New("connection refused"), false},
	}
	for _, c := range cases {
		if got := blockedByPolicy(c.err); got != c.want {
			t.Errorf("blockedByPolicy(%v) = %v, quería %v", c.err, got, c.want)
		}
	}
}

func TestBlockedStatusOffersStore(t *testing.T) {
	a := &App{Version: "0.6.3"}
	a.appLatest = &update.Release{Version: "0.6.4"}
	if u := a.appUpdateStatus(state.State{}); u.Blocked || !u.Available {
		t.Fatalf("sin bloqueo: %+v", u)
	}
	a.appBlocked = "0.6.4"
	if u := a.appUpdateStatus(state.State{}); !u.Blocked || u.StoreURL != StoreURL {
		t.Fatalf("bloqueada: ofrece la Store: %+v", u)
	}
	a.appLatest = &update.Release{Version: "0.6.5"} // otra versión: se vuelve a probar
	if u := a.appUpdateStatus(state.State{}); u.Blocked {
		t.Fatalf("la 0.6.5 no está bloqueada: %+v", u)
	}
}
