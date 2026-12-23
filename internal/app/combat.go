package app

import (
	"errors"
	"io/fs"
	"strconv"
	"time"

	"github.com/mgaliano-lab/rebirth-track-uploader/internal/addon"
	"github.com/mgaliano-lab/rebirth-track-uploader/internal/combat"
	"github.com/mgaliano-lab/rebirth-track-uploader/internal/logs"
	"github.com/mgaliano-lab/rebirth-track-uploader/internal/state"
	"github.com/mgaliano-lab/rebirth-track-uploader/internal/wow"
)

// El rendimiento se calcula en la PC: la app lee los registros de combate, puntúa a cada jugador en
// cada jefe de banda y deja Combat.lua en la carpeta del addon. No sube nada de esto. Va aparte del
// ciclo de subida: corre seguido, para que alcance con un /reload al terminar el jefe.
const combatEvery = 20 * time.Second

func (a *App) watchCombat(stop <-chan struct{}) {
	t := time.NewTicker(combatEvery)
	defer t.Stop()
	for {
		a.SyncCombat()
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}

// SyncCombat lee lo nuevo de los registros de cada versión de WoW y actualiza Combat.lua. Vale lo
// mismo que para subir: nada antes de aceptar y vincular, y de lo anterior a la aceptación solo los
// registros que el usuario importó.
func (a *App) SyncCombat() {
	a.combatRun.Lock()
	defer a.combatRun.Unlock()
	s := a.Store.Read()
	if s.ConsentAt == nil || s.Token == "" || s.CombatOff {
		return
	}
	dir := a.Store.Dir()
	if a.combat == nil {
		a.combat = combat.Load(dir)
	}
	oldest := time.Now().Add(-combat.Keep)
	_, installs := a.Installs()
	changed := false
	for _, in := range installs {
		if s.Disabled[in.Flavor] {
			continue
		}
		files, err := logs.List(in.LogsDir())
		if err != nil {
			continue // sin carpeta Logs todavía
		}
		found := 0
		for _, f := range files {
			key := in.Flavor + "/" + f.Name
			since := *s.ConsentAt
			imported := a.Store.File(key).Imported
			if imported || since.Before(oldest) {
				since = oldest
			}
			if f.ModTime.Before(since) {
				continue
			}
			n, read, err := a.combat.Update(key, in.Flavor, f.Path, f.Size, f.ModTime.Year(), since, imported)
			if err != nil {
				a.combatError(in, err)
				continue
			}
			found += n
			changed = changed || read
		}
		if found > 0 {
			a.log("info", "Leí %s de %s: /reload en el juego y /rt jugadores para ver el rendimiento.", plural(found, "encuentro nuevo", "encuentros nuevos"), in.Label)
		}
	}
	if a.combat.Trim(time.Now()) || changed {
		if err := a.combat.Save(dir); err != nil {
			a.log("error", "No pude guardar el rendimiento: %v", err)
		}
	}
	for _, in := range installs {
		if s.Disabled[in.Flavor] {
			continue
		}
		_, err := addon.WriteCombat(in.AddOnsDir(), combat.Lua(a.combat.Fights[in.Flavor]))
		a.combatError(in, err)
	}
	a.mu.Lock()
	a.combatAt = time.Now()
	a.mu.Unlock()
}

// combatError avisa una vez por error y por versión de WoW (se reintenta en cada vuelta).
func (a *App) combatError(in wow.Install, err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if a.combatErr == nil {
		a.combatErr = map[string]string{}
	}
	same := a.combatErr[in.Flavor] == msg
	a.combatErr[in.Flavor] = msg
	if err == nil || same {
		return
	}
	if errors.Is(err, fs.ErrPermission) {
		a.log("error", "No pude actualizar el rendimiento en %s: Windows no dejó leer el registro o reemplazar %s. Se reintenta solo.", in.Label, addon.CombatFile)
		return
	}
	a.log("error", "Rendimiento en %s: %v (se reintenta solo)", in.Label, err)
}

// SetCombat prende o apaga el cálculo del rendimiento en esta PC. Al apagarlo se borra lo guardado y
// el archivo del addon queda vacío.
func (a *App) SetCombat(on bool) {
	a.Store.Update(func(s *state.State) { s.CombatOff = !on })
	if on {
		a.log("info", "Rendimiento activado: se calcula en esta PC con los registros de combate.")
		go a.SyncCombat()
		return
	}
	a.combatRun.Lock()
	defer a.combatRun.Unlock()
	a.combat = combat.Empty()
	if err := a.combat.Save(a.Store.Dir()); err != nil {
		a.log("error", "No pude borrar el rendimiento guardado: %v", err)
	}
	_, installs := a.Installs()
	for _, in := range installs {
		if _, err := addon.WriteCombat(in.AddOnsDir(), combat.Lua(nil)); err != nil {
			a.log("error", "No pude vaciar %s en %s: %v", addon.CombatFile, in.Label, err)
		}
	}
	a.log("info", "Rendimiento desactivado: borré lo que la app tenía calculado.")
}

// CombatView es lo que muestra la pestaña «Rendimiento» para una versión de WoW.
type CombatView struct {
	Flavor  string           `json:"flavor"`
	Label   string           `json:"label"`
	Players []combat.Summary `json:"players"`
	Fights  []*combat.Fight  `json:"fights"`
}

type CombatStatus struct {
	On   bool         `json:"on"`
	At   *time.Time   `json:"at"`
	Wows []CombatView `json:"wows"`
}

func (a *App) CombatStatus() CombatStatus {
	st := CombatStatus{On: !a.Store.Read().CombatOff, Wows: []CombatView{}}
	a.mu.Lock()
	if !a.combatAt.IsZero() {
		t := a.combatAt
		st.At = &t
	}
	a.mu.Unlock()
	_, installs := a.Installs()
	a.combatRun.Lock()
	defer a.combatRun.Unlock()
	if a.combat == nil {
		return st
	}
	for _, in := range installs {
		if l := a.combat.Fights[in.Flavor]; len(l) > 0 {
			// Las peleas no cambian una vez guardadas: alcanza con copiar la lista.
			st.Wows = append(st.Wows, CombatView{Flavor: in.Flavor, Label: in.Label, Players: combat.Summaries(l), Fights: append([]*combat.Fight{}, l...)})
		}
	}
	return st
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
