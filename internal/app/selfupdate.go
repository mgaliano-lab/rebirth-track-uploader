package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/mgaliano-lab/rebirth-track-uploader/internal/state"
	"github.com/mgaliano-lab/rebirth-track-uploader/internal/update"
)

// Cómo se instaló la app, que define cómo se actualiza:
//   - store: la actualiza la Microsoft Store; la app solo avisa que hay una versión nueva y abre
//     su página en la Store (una app de la Store no puede reemplazarse a sí misma).
//   - installer: se bajó el instalador; se corre la versión nueva en modo silencioso.
//   - portable: el .exe suelto; se reemplaza a sí mismo.
func InstallMode() string {
	if Packaged() {
		return "store"
	}
	exe, err := os.Executable()
	if err != nil {
		return "portable"
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "Desinstalar.exe")); err == nil {
		return "installer"
	}
	return "portable"
}

type AppUpdate struct {
	Mode      string `json:"mode"`
	Auto      bool   `json:"auto"`
	Latest    string `json:"latest,omitempty"`
	PageURL   string `json:"pageUrl,omitempty"`
	StoreURL  string `json:"storeUrl,omitempty"` // solo instalada desde la Store
	Available bool   `json:"available"`
	Updating  bool   `json:"updating"`
	// Búsqueda: en curso, y cómo terminó la última (error si no se pudo consultar GitHub).
	Checking  bool       `json:"checking"`
	CheckedAt *time.Time `json:"checkedAt,omitempty"`
	Error     string     `json:"error,omitempty"`
	// Windows no deja correr el instalador nuevo (sin firmar): se ofrece la Microsoft Store.
	Blocked bool `json:"blocked,omitempty"`
}

// beginAppCheck marca una búsqueda en curso; false si ya hay una o se está actualizando.
func (a *App) beginAppCheck() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.appChecking || a.updating {
		return false
	}
	a.appChecking = true
	return true
}

// CheckApp es la revisión automática (al abrir la app y cada 6 horas): si hay una versión nueva y
// está activada la actualización automática, la instala y reinicia la app.
func (a *App) CheckApp() {
	if a.beginAppCheck() {
		a.checkApp(false, false)
	}
}

// StartAppCheck es el botón «Buscar actualización» (install=false: solo consulta y avisa) o
// «Actualizar a vX» (install=true). Corre en segundo plano; el panel ve la búsqueda en curso.
func (a *App) StartAppCheck(install bool) bool {
	if !a.beginAppCheck() {
		return false
	}
	go a.checkApp(true, install)
	return true
}

func (a *App) checkApp(user, install bool) {
	mode := InstallMode()
	rel, err := update.Latest()
	now := time.Now()
	a.mu.Lock()
	a.appChecking = false
	a.appCheckedAt = &now
	a.appCheckErr = ""
	if err != nil {
		a.appCheckErr = "no pude buscar actualizaciones: " + err.Error()
	}
	a.mu.Unlock()
	if err != nil {
		if user {
			a.log("error", "No pude buscar actualizaciones de la app: %v", err)
		}
		return
	}
	a.mu.Lock()
	prev := a.appLatest
	a.appLatest = &rel
	a.mu.Unlock()
	newer := update.Newer(rel.Version, a.Version)
	if mode == "store" {
		// Se avisa una vez por versión; actualizar es abrir la Store (OpenStore).
		if newer && (user || prev == nil || prev.Version != rel.Version) {
			a.log("info", "Hay una versión nueva de la app (v%s): actualizala desde la Microsoft Store.", rel.Version)
		} else if user {
			a.log("info", "La app está al día (v%s).", a.Version)
		}
		return
	}
	if !newer {
		if user {
			a.log("info", "La app está al día (v%s).", a.Version)
		}
		return
	}
	a.mu.Lock()
	blocked := a.appBlocked == rel.Version
	if blocked {
		a.appCheckErr = blockedMsg
	}
	a.mu.Unlock()
	if blocked && !(user && install) {
		return // reintentar solo no sirve: Windows lo va a volver a bloquear
	}
	if user && !install {
		a.log("info", "Hay una versión nueva de la app: v%s.", rel.Version)
		return
	}
	if !user && !a.Store.Read().AppAuto {
		return
	}
	a.mu.Lock()
	if a.updating {
		a.mu.Unlock()
		return
	}
	a.updating = true
	a.mu.Unlock()
	a.log("info", "Actualizando la app a v%s…", rel.Version)
	dir, _ := state.Dir()
	asset := rel.Portable
	if mode == "installer" {
		asset = rel.Setup
	}
	path, err := update.Download(rel, asset, filepath.Join(dir, "updates"))
	if err == nil {
		if a.BeforeUpdate != nil {
			a.BeforeUpdate()
		}
		err = applyUpdate(mode, path)
	}
	if err != nil {
		a.mu.Lock()
		a.updating = false
		a.appCheckErr = "no se pudo actualizar: " + err.Error()
		if blockedByPolicy(err) {
			a.appBlocked, a.appCheckErr = rel.Version, blockedMsg
		}
		a.mu.Unlock()
		a.log("error", "No se pudo actualizar la app: %v", err)
		return
	}
	a.log("info", "Versión v%s lista: la app se reinicia.", rel.Version)
	if a.Quit != nil {
		a.Quit()
	}
}

// StoreURL abre la página de la app en la Microsoft Store (ahí está el botón Actualizar).
const StoreURL = "ms-windows-store://pdp/?productid=9NHNP7JCN1BG"

// OpenStore abre la Microsoft Store en la página de la app para actualizarla.
func (a *App) OpenStore() {
	if a.OpenURL != nil {
		a.OpenURL(StoreURL)
	}
}

func (a *App) SetAppAuto(v bool) { a.Store.Update(func(s *state.State) { s.AppAuto = v }) }

func (a *App) appUpdateStatus(s state.State) AppUpdate {
	u := AppUpdate{Mode: InstallMode(), Auto: s.AppAuto}
	if u.Mode == "store" {
		u.StoreURL = StoreURL
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	u.Updating, u.Checking, u.CheckedAt, u.Error = a.updating, a.appChecking, a.appCheckedAt, a.appCheckErr
	if a.appLatest != nil {
		u.Latest, u.PageURL = a.appLatest.Version, a.appLatest.PageURL
		u.Available = update.Newer(a.appLatest.Version, a.Version)
		if u.Available && a.appBlocked == u.Latest {
			u.Blocked, u.StoreURL = true, StoreURL
		}
	}
	return u
}

// CleanupUpdate borra lo que quedó de una actualización anterior (el .exe viejo y las descargas).
func CleanupUpdate() {
	if exe, err := os.Executable(); err == nil {
		os.Remove(exe + ".old")
	}
	if dir, err := state.Dir(); err == nil {
		os.RemoveAll(filepath.Join(dir, "updates"))
	}
}

const blockedMsg = "Windows bloqueó el instalador nuevo (Control inteligente de aplicaciones): todavía no está firmado. " +
	"Instalá la app desde la Microsoft Store, que no la bloquea y se actualiza sola; después podés desinstalar esta versión."

// blockedByPolicy: Windows no dejó correr el instalador por una directiva (Control inteligente de
// aplicaciones / WDAC: 4551; AppLocker o directiva de restricción de software: 1260).
func blockedByPolicy(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) && (errno == 4551 || errno == 1260) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "control de aplicaciones") || strings.Contains(msg, "application control") ||
		strings.Contains(msg, "blocked by group policy") || strings.Contains(msg, "bloqueado por la directiva")
}
