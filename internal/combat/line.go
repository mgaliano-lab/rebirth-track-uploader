// Package combat lee el registro de combate en la PC y saca de cada pelea contra un jefe de banda qué
// hizo cada jugador: daño, sanación, muertes, daño evitable y un puntaje. No sube nada: el resultado
// queda en la carpeta de la app y en Combat.lua, dentro del addon, para verlo en el juego.
//
// El formato es el mismo que lee el sitio (server/utils/combatParser.ts de raidtrack).
package combat

import (
	"strconv"
	"strings"
	"time"
)

// line es una línea del registro: hora (ms UTC), evento y campos (f[0] es el evento).
type line struct {
	t  int64
	ev string
	f  []string
}

// split separa por comas respetando comillas y listas [..] / (..).
func split(s string) []string {
	out := make([]string, 0, 40)
	quoted, depth, start := false, 0, 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '[' || c == '(':
			depth++
		case c == ']' || c == ')':
			depth--
		case c == ',' && depth == 0:
			out = append(out, unquote(s[start:i]))
			start = i + 1
		}
	}
	return append(out, unquote(s[start:]))
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

// eventOf devuelve el evento sin separar toda la línea (la mayoría se descarta).
func eventOf(s string) (stamp, rest, ev string, ok bool) {
	i := strings.Index(s, "  ")
	if i < 0 {
		return "", "", "", false
	}
	stamp, rest = s[:i], s[i+2:]
	if j := strings.IndexByte(rest, ','); j >= 0 {
		return stamp, rest, rest[:j], true
	}
	return stamp, rest, rest, true
}

// stampMs lee "12/17/2026 22:07:20.005-3" (año y zona opcionales). Sin zona, la de la PC.
func stampMs(s string, year int) (int64, bool) {
	date, clock, ok := strings.Cut(s, " ")
	if !ok {
		return 0, false
	}
	d := strings.Split(date, "/")
	if len(d) < 2 || len(d) > 3 {
		return 0, false
	}
	zone := ""
	if i := strings.IndexAny(clock, "+-"); i >= 0 {
		clock, zone = clock[:i], clock[i:]
	}
	h := strings.Split(clock, ":")
	if len(h) != 3 {
		return 0, false
	}
	sec, frac, _ := strings.Cut(h[2], ".")
	frac = (frac + "000")[:3]
	var n [6]int
	for i, v := range []string{d[0], d[1], h[0], h[1], sec, frac} {
		x, err := strconv.Atoi(v)
		if err != nil {
			return 0, false
		}
		n[i] = x
	}
	if len(d) == 3 {
		y, err := strconv.Atoi(d[2])
		if err != nil {
			return 0, false
		}
		if y < 100 {
			y += 2000
		}
		year = y
	}
	loc, off := time.Local, int64(0)
	if zone != "" {
		z, err := strconv.ParseFloat(zone, 64)
		if err != nil {
			return 0, false
		}
		loc, off = time.UTC, int64(z*3600_000)
	}
	return time.Date(year, time.Month(n[0]), n[1], n[2], n[3], n[4], n[5]*1e6, loc).UnixMilli() - off, true
}

func at(f []string, i int) string {
	if i >= 0 && i < len(f) {
		return f[i]
	}
	return ""
}

func num(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func isGUID(s string) bool {
	if s == "0000000000000000" {
		return true
	}
	for _, p := range []string{"Player-", "Creature-", "Pet-", "Vehicle-", "GameObject-"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func isPlayer(g string) bool { return strings.HasPrefix(g, "Player-") }

// Flags de unidad (COMBATLOG_OBJECT_*).
func flags(s string) uint64 {
	n, _ := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 64)
	return n
}
func inGroup(f string) bool { return flags(f)&0x7 != 0 }   // mío, de mi grupo o de mi banda
func isFoe(f string) bool   { return flags(f)&0x60 != 0 }  // hostil o neutral
func isNPC(f string) bool   { return flags(f)&0x800 != 0 } // tipo NPC

func prefixEnd(ev string) int {
	switch {
	case strings.HasPrefix(ev, "SWING_"):
		return 9
	case strings.HasPrefix(ev, "ENVIRONMENTAL_"):
		return 10
	}
	return 12
}

// suffix ubica dónde empiezan las cantidades: después del bloque avanzado si lo hay. Su largo cambia
// entre versiones, así que se busca por la posición (x, y con decimales, mapa, orientación).
func suffix(f []string, ev string) (s int, guid, owner string) {
	p := prefixEnd(ev)
	if ev == "ENVIRONMENTAL_DAMAGE" { // el tipo («Falling») va después del bloque avanzado
		p = 9
	}
	if isGUID(at(f, p)) {
		for off := 14; off >= 11; off-- {
			j := p + off
			if decimal(at(f, j)) && decimal(at(f, j+1)) && decimal(at(f, j+3)) && !strings.HasPrefix(at(f, j+3), "-") {
				if ev == "ENVIRONMENTAL_DAMAGE" {
					return j + 6, f[p], f[p+1]
				}
				return j + 5, f[p], f[p+1]
			}
		}
	}
	if ev == "ENVIRONMENTAL_DAMAGE" {
		return 10, "", ""
	}
	return p, "", ""
}

func decimal(s string) bool {
	if !strings.Contains(s, ".") {
		return false
	}
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

// damage: cantidad sin lo que sobró al matar. Los clientes modernos suman la cantidad base:
// amount, base, overkill, …; los viejos: amount, overkill, ….
func damage(f []string, s int) int64 {
	n := num(at(f, s))
	if at(f, s+1) == "-1" {
		return max(0, n)
	}
	if over := num(at(f, s+2)); over > 0 && over < n {
		n -= over
	}
	return max(0, n)
}

// heal: sanación que sirvió y la que sobró.
func heal(f []string, s int) (good, over int64) {
	n := num(at(f, s))
	if len(f)-s >= 5 {
		over = num(at(f, s+2))
	} else {
		over = num(at(f, s+1))
	}
	return max(0, n-over), max(0, over)
}

// absorbed: quién puso el escudo y cuánto absorbió (SPELL_ABSORBED, de golpe o de hechizo).
func absorbed(f []string) (guid, flag string, n int64) {
	for _, i := range []int{12, 9} {
		if isGUID(at(f, i)) {
			return f[i], at(f, i+2), num(at(f, i+7))
		}
	}
	return "", "", 0
}
