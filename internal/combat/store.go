package combat

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Keep: lo que se guarda, igual que la asistencia y el botín del sitio (8 semanas).
const (
	Keep      = 56 * 24 * time.Hour
	maxFights = 300 // por versión de WoW
	maxInGame = 100 // con el detalle de cada jugador, dentro del addon
	version   = 1   // sube cuando cambia lo que se calcula: se vuelve a leer todo
)

// Progress es hasta dónde se leyó un registro.
type Progress struct {
	Offset  int64  `json:"offset"`
	Forever bool   `json:"forever,omitempty"`
	Zone    string `json:"zone,omitempty"`
	Full    bool   `json:"full,omitempty"` // leído también lo anterior al consentimiento (lo importó el usuario)
}

// Data es lo que queda en disco (combat.json, en la carpeta de la app).
type Data struct {
	Version int                 `json:"version"`
	Files   map[string]Progress `json:"files"`
	Fights  map[string][]*Fight `json:"fights"` // por versión de WoW

	seen map[string]int64 // tamaño en la última lectura: sin cambios no se relee una pelea sin cerrar
}

const file = "combat.json"

func Empty() *Data {
	return &Data{Version: version, Files: map[string]Progress{}, Fights: map[string][]*Fight{}}
}

func Load(dir string) *Data {
	d := &Data{}
	if b, err := os.ReadFile(filepath.Join(dir, file)); err == nil {
		_ = json.Unmarshal(b, d) // dañado: se vuelve a leer de los registros
	}
	if d.Version != version {
		return Empty()
	}
	if d.Files == nil {
		d.Files = map[string]Progress{}
	}
	if d.Fights == nil {
		d.Fights = map[string][]*Fight{}
	}
	return d
}

func (d *Data) Save(dir string) error {
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, file+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, file))
}

// Add suma una pelea si no estaba (la misma puede estar en dos archivos). Devuelve si era nueva.
func (d *Data) Add(flavor string, f *Fight) bool {
	for _, x := range d.Fights[flavor] {
		if x.Enc == f.Enc && x.ID == f.ID {
			return false
		}
	}
	d.Fights[flavor] = append(d.Fights[flavor], f)
	return true
}

// Trim ordena (la más nueva primero) y descarta lo viejo. Devuelve si sacó algo.
func (d *Data) Trim(now time.Time) bool {
	cut := now.Add(-Keep).UnixMilli()
	changed := false
	for k, l := range d.Fights {
		n := len(l)
		l = slices.DeleteFunc(l, func(f *Fight) bool { return f.ID < cut })
		slices.SortFunc(l, func(a, b *Fight) int { return cmp.Compare(b.ID, a.ID) })
		if len(l) > maxFights {
			l = l[:maxFights]
		}
		changed = changed || len(l) != n
		d.Fights[k] = l
	}
	return changed
}

// Summary es el promedio de un jugador en todas sus peleas.
type Summary struct {
	Name   string `json:"name"`
	Role   string `json:"role"`
	Fights int    `json:"fights"`
	Kills  int    `json:"kills"`
	Score  int    `json:"score"`
	Out    int    `json:"out"`
	Act    int    `json:"act"`
	Avo    int    `json:"avo"`
	Sur    int    `json:"sur"`
}

// Summaries promedia el puntaje de cada jugador (solo peleas con puntaje), del mejor al peor.
func Summaries(fights []*Fight) []Summary {
	type acc struct {
		Summary
		sum, n [5]int
		roles  map[string]int
	}
	by := map[string]*acc{}
	for _, f := range fights {
		for _, p := range f.Players {
			if p.Score < 0 {
				continue
			}
			a := by[p.Name]
			if a == nil {
				a = &acc{Summary: Summary{Name: p.Name}, roles: map[string]int{}}
				by[p.Name] = a
			}
			a.Fights++
			if f.Kill {
				a.Kills++
			}
			a.roles[p.Role]++
			for i, v := range []int{p.Score, p.Out, p.Act, p.Avo, p.Sur} {
				if v >= 0 {
					a.sum[i] += v
					a.n[i]++
				}
			}
		}
	}
	out := make([]Summary, 0, len(by))
	for _, a := range by {
		avg := func(i int) int {
			if a.n[i] == 0 {
				return -1
			}
			return int(math.Round(float64(a.sum[i]) / float64(a.n[i])))
		}
		a.Score, a.Out, a.Act, a.Avo, a.Sur = avg(0), avg(1), avg(2), avg(3), avg(4)
		for _, r := range []string{"d", "h", "t"} { // el rol más usado
			if a.roles[r] > a.roles[a.Role] || a.Role == "" && a.roles[r] > 0 {
				a.Role = r
			}
		}
		out = append(out, a.Summary)
	}
	slices.SortFunc(out, func(a, b Summary) int { return cmp.Or(cmp.Compare(b.Score, a.Score), strings.Compare(a.Name, b.Name)) })
	return out
}

// clean saca lo que rompería el texto de Lua o el separador de campos.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`;"\|`, r) {
			return ' '
		}
		return r
	}, s)
}

func list(l []int64) string {
	s := make([]string, len(l))
	for i, x := range l {
		s[i] = strconv.FormatInt(x, 10)
	}
	return strings.Join(s, ",")
}

func row(v ...any) string {
	s := make([]string, len(v))
	for i, x := range v {
		s[i] = clean(fmt.Sprint(x))
	}
	return `"` + strings.Join(s, ";") + `"`
}

// Lua arma Combat.lua. No lleva la hora en que se escribió: si no hay peleas nuevas, queda igual y el
// archivo no se toca.
//
//	RebirthTrackCombat = { v = 1,
//	  players = { "Nombre Apellido;rol;peleas;muertes de jefe;puntaje;salida;actividad;evitable;vivo", … },
//	  fights = { { "hora;encuentro;jefe;instancia;tamaño;segundos;1 si murió;1 si hay daño evitable conocido;cada cuántos segundos;daño,…;sanación,…",
//	    "Nombre Apellido;rol;daño;sanación;recibido;evitable;muertes;vivo s;activo s;cortes;disipó;puntaje;salida;actividad;evitable;vivo", … }, … } }
func Lua(fights []*Fight) []byte {
	var b strings.Builder
	b.WriteString("-- Lo que la app leyó del registro de combate de esta PC. Lo escribe Rebirth Track Uploader.\n")
	b.WriteString("RebirthTrackCombat = {\n  v = 1,\n  players = {\n")
	for _, s := range Summaries(fights) {
		b.WriteString("    " + row(s.Name, s.Role, s.Fights, s.Kills, s.Score, s.Out, s.Act, s.Avo, s.Sur) + ",\n")
	}
	b.WriteString("  },\n  fights = {\n")
	for i, f := range fights {
		if i == maxInGame {
			break
		}
		b.WriteString("    { " + row(f.ID/1000, f.Enc, f.Boss, f.Instance, f.Size, f.Ms/1000, bit(f.Kill), bit(f.Rules), f.Step, list(f.Dps), list(f.Hps)) + ",\n")
		for _, p := range f.Players {
			b.WriteString("      " + row(p.Name, p.Role, p.Damage, p.Heal, p.Taken, p.Avoid, p.Deaths, p.AliveMs/1000, p.ActMs/1000,
				p.Kicks, p.Dispels, p.Score, p.Out, p.Act, p.Avo, p.Sur) + ",\n")
		}
		b.WriteString("    },\n")
	}
	b.WriteString("  },\n}\n")
	return []byte(b.String())
}

func bit(v bool) int {
	if v {
		return 1
	}
	return 0
}

// Update lee lo nuevo de un registro. Devuelve cuántas peleas sumó y si avanzó en el archivo (la
// pelea en curso queda para la próxima vez). No guarda peleas anteriores a since; full: el usuario
// importó el registro entero, así que se vuelve a leer desde el principio.
func (d *Data) Update(key, flavor, path string, size int64, year int, since time.Time, full bool) (int, bool, error) {
	pr := d.Files[key]
	if size < pr.Offset || full && !pr.Full { // se truncó, se reemplazó o se importó
		pr = Progress{Full: full}
	}
	if last, ok := d.seen[key]; size == pr.Offset || ok && last == size && pr.Full == d.Files[key].Full {
		return 0, false, nil
	}
	p := NewParser(pr.Offset, pr.Forever, pr.Zone, year)
	n := 0
	err := p.Read(path, func(f *Fight) {
		if f.ID >= since.UnixMilli() && d.Add(flavor, f) {
			n++
		}
	})
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}
	if err == nil {
		if d.seen == nil {
			d.seen = map[string]int64{}
		}
		d.seen[key] = p.Offset
	}
	next := Progress{Offset: p.Safe, Forever: p.Forever, Zone: p.SafeZone, Full: pr.Full}
	read := next != d.Files[key]
	d.Files[key] = next
	return n, read, err
}
