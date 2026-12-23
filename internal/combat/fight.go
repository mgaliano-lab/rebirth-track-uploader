package combat

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// Fight es una pelea contra un jefe de banda, terminada.
type Fight struct {
	ID       int64    `json:"id"` // inicio (ms) — con el encuentro, la identifica
	Enc      int      `json:"enc"`
	Boss     string   `json:"boss"`
	Instance string   `json:"instance"`
	Size     int      `json:"size"`
	Ms       int64    `json:"ms"`
	Kill     bool     `json:"kill"`
	Rules    bool     `json:"rules"` // hay daño evitable conocido para este jefe
	Players  []Player `json:"players"`
	// Lo que hizo la banda entera cada Step segundos, por segundo. Las peleas de antes de la 0.7.1 no lo traen.
	Step int     `json:"step,omitempty"`
	Dps  []int64 `json:"dps,omitempty"`
	Hps  []int64 `json:"hps,omitempty"`
}

// Player es lo que hizo un jugador en una pelea. Las partes del puntaje van de 0 a 100; -1 = no aplica.
type Player struct {
	Name    string `json:"name"`
	Role    string `json:"role"` // d | h | t
	Damage  int64  `json:"damage"`
	Heal    int64  `json:"heal"`
	Over    int64  `json:"over"`
	Taken   int64  `json:"taken"`
	Avoid   int64  `json:"avoid"`
	Deaths  int    `json:"deaths"`
	AliveMs int64  `json:"alive"`
	ActMs   int64  `json:"active"`
	Kicks   int    `json:"kicks"`
	Dispels int    `json:"dispels"`
	Score   int    `json:"score"`
	Out     int    `json:"out"` // daño o sanación contra los de su rol
	Act     int    `json:"act"` // tiempo activo contra los de su rol
	Avo     int    `json:"avo"` // daño evitable
	Sur     int    `json:"sur"` // tiempo vivo
}

type unit struct {
	Player
	flagged  bool
	swings   int   // golpes cuerpo a cuerpo que le tiraron
	bossHits int   // los del jefe
	avoidAll int64 // evitable para cualquiera
	avoidNT  int64 // evitable si no es tanque
	maxHP    int64
	last     int64 // última acción
	deadAt   int64
}

// minFight: un pull que se resetea al toque no dice nada.
const minFight = 20_000

// minScore: con menos de un minuto se guarda la pelea, sin puntajes.
const minScore = 60_000

// maxGap: lo que cuenta como «ocupado» entre una acción y la siguiente.
const maxGap = 3500

// maxBins: columnas que entran en el gráfico del addon.
const maxBins = 60

type open struct {
	Fight
	units    map[string]*unit
	dmg, hea []int64 // de la banda, segundo a segundo
}

// tick suma n al segundo en el que pasó. Lo de antes del inicio cuenta en el primero.
func (o *open) tick(l *[]int64, t, n int64) {
	i := int(max(0, t-o.ID) / 1000)
	if i > 4*3600 { // una hora mal leída no puede pedir memoria sin límite
		return
	}
	for len(*l) <= i {
		*l = append(*l, 0)
	}
	(*l)[i] += n
}

// bins junta los segundos en a lo sumo maxBins tramos y los pasa a «por segundo».
func bins(l []int64, ms int64, step int) []int64 {
	secs := int((ms + 999) / 1000)
	out := make([]int64, (secs+step-1)/step)
	for i, n := range l {
		out[min(i/step, len(out)-1)] += n
	}
	for i := range out {
		out[i] /= int64(min(step, secs-i*step)) // el último tramo puede ser más corto
	}
	return out
}

func (o *open) unit(guid, name string) *unit {
	u := o.units[guid]
	if u == nil {
		u = &unit{}
		o.units[guid] = u
	}
	if u.Name == "" {
		u.Name = name
	}
	return u
}

func (u *unit) action(t int64) {
	if u.deadAt > 0 { // revivió
		u.AliveMs -= t - u.deadAt
		u.deadAt, u.last = 0, 0
	}
	if u.last > 0 {
		u.ActMs += min(max(0, t-u.last), maxGap)
	}
	u.last = t
}

// close termina la cuenta de cada uno y pone rol y puntaje.
func (o *open) close(end int64, kill bool) *Fight {
	o.Ms, o.Kill = end-o.ID, kill
	if o.Ms < minFight {
		return nil
	}
	rules := avoidable[o.Enc]
	o.Rules = rules != nil
	var us []*unit
	swings, boss := 0, 0
	for _, u := range o.units {
		if !u.flagged || u.Name == "" {
			continue
		}
		u.AliveMs += o.Ms
		if u.deadAt > 0 {
			u.AliveMs -= end - u.deadAt
		}
		if u.last > 0 && u.deadAt == 0 {
			u.ActMs += min(end-u.last, maxGap)
		}
		u.AliveMs = min(max(u.AliveMs, 0), o.Ms)
		u.ActMs = min(u.ActMs, u.AliveMs)
		swings += u.swings
		boss += u.bossHits
		us = append(us, u)
	}
	for _, u := range us {
		// Tanque: le pega el jefe, o sostiene a los esbirros (el segundo tanque).
		held := boss >= 10 && u.bossHits*100 >= boss*15 || swings > 0 && u.swings*100 >= swings*15
		switch {
		case o.Ms < minScore: // un intento tan corto no alcanza para saber el rol
		case held && u.Heal <= u.Damage:
			u.Role = "t"
		case u.Heal > u.Damage:
			u.Role = "h"
		default:
			u.Role = "d"
		}
		u.Avoid = u.avoidAll
		if u.Role != "t" {
			u.Avoid += u.avoidNT
		}
	}
	for _, u := range us {
		u.Score, u.Out, u.Act, u.Avo, u.Sur = -1, -1, -1, -1, -1
	}
	if o.Ms >= minScore {
		score(us, o.Ms, o.Rules)
	}
	for _, u := range us {
		o.Players = append(o.Players, u.Player)
	}
	slices.SortFunc(o.Players, func(a, b Player) int {
		return cmp.Or(cmp.Compare(b.Damage+b.Heal, a.Damage+a.Heal), strings.Compare(a.Name, b.Name))
	})
	o.Step = int((o.Ms + maxBins*1000 - 1) / (maxBins * 1000))
	o.Dps, o.Hps = bins(o.dmg, o.Ms, o.Step), bins(o.hea, o.Ms, o.Step)
	return &o.Fight
}

// Pesos del puntaje por rol. Al tanque no se le compara el daño: lo suyo es aguantar.
var weights = map[string][4]float64{ // salida, actividad, evitable, vivo
	"d": {50, 20, 15, 15},
	"h": {50, 15, 15, 20},
	"t": {0, 35, 30, 35},
}

func score(us []*unit, ms int64, rules bool) {
	perSec := func(u *unit) float64 {
		n := u.Damage
		if u.Role == "h" {
			n = u.Heal
		}
		// Por tiempo vivo, para no castigar dos veces una muerte; con muy poco tiempo, el de la pelea.
		d := u.AliveMs
		if d < 30_000 {
			d = ms
		}
		return float64(n) / float64(max(d, 1))
	}
	active := func(u *unit) float64 { return float64(u.ActMs) / float64(max(u.AliveMs, 1)) }
	for _, role := range []string{"d", "h", "t"} {
		var same []*unit
		for _, u := range us {
			if u.Role == role {
				same = append(same, u)
			}
		}
		// Con menos de tres del mismo rol no hay contra quién comparar.
		refOut, refAct := 0.0, 1.0
		if len(same) >= 3 {
			refOut, refAct = top(same, perSec), top(same, active)
		}
		w := weights[role]
		for _, u := range same {
			u.Out, u.Avo = -1, -1
			if w[0] > 0 && refOut > 0 {
				u.Out = pct(perSec(u) / refOut)
			}
			if refAct <= 0 {
				refAct = 1
			}
			u.Act = pct(active(u) / refAct)
			u.Sur = pct(float64(u.AliveMs) / float64(ms))
			switch {
			case !rules:
			case u.Avoid == 0:
				u.Avo = 100
			case u.maxHP > 0:
				u.Avo = pct(1 - float64(u.Avoid)/float64(2*u.maxHP)) // comerse dos vidas enteras = 0
			}
			sum, tot := 0.0, 0.0
			for i, v := range []int{u.Out, u.Act, u.Avo, u.Sur} {
				if v >= 0 {
					sum += float64(v) * w[i]
					tot += w[i]
				}
			}
			u.Score = int(math.Round(sum / max(tot, 1)))
		}
	}
}

// top es el promedio del cuarto de arriba: una vara alta que un solo caso raro no mueve.
func top(us []*unit, fn func(*unit) float64) float64 {
	v := make([]float64, len(us))
	for i, u := range us {
		v[i] = fn(u)
	}
	slices.SortFunc(v, func(a, b float64) int { return cmp.Compare(b, a) })
	n := max(1, (len(v)+3)/4)
	sum := 0.0
	for _, x := range v[:n] {
		sum += x
	}
	return sum / float64(n)
}

func pct(x float64) int { return int(math.Round(100 * min(1, max(0, x)))) }
