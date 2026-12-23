package combat

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strings"
)

const foreverProject = "18"

// Parser lee un archivo de a tramos y junta las peleas terminadas. Safe es hasta dónde está todo
// resuelto: si la app se cierra en medio de una pelea, la próxima vez se vuelve a leer desde ahí.
type Parser struct {
	Offset, Safe int64
	Forever      bool
	Zone         string
	SafeZone     string // la zona en Safe
	year         int
	cur          *open
	owners       map[string]string // mascota → jugador
}

func NewParser(offset int64, forever bool, zone string, year int) *Parser {
	return &Parser{Offset: offset, Safe: offset, Forever: forever, Zone: zone, SafeZone: zone, year: year, owners: map[string]string{}}
}

// Read sigue desde Offset hasta la última línea completa y le pasa cada pelea terminada a done.
func (p *Parser) Read(path string, done func(*Fight)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Seek(p.Offset, io.SeekStart); err != nil {
		return err
	}
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		s, err := r.ReadString('\n')
		if errors.Is(err, io.EOF) {
			return nil // lo que quede sin \n está a medio escribir
		}
		if err != nil {
			return err
		}
		p.Offset += int64(len(s))
		p.feed(strings.TrimRight(s, "\r\n"), done)
		if p.cur == nil {
			p.Safe, p.SafeZone = p.Offset, p.Zone
		}
	}
}

func (p *Parser) feed(s string, done func(*Fight)) {
	stamp, rest, ev, ok := eventOf(s)
	if !ok {
		return
	}
	switch ev {
	case "COMBAT_LOG_VERSION":
		f := split(rest)
		for i := range f {
			if f[i] == "PROJECT_ID" {
				p.Forever = at(f, i+1) == foreverProject
			}
		}
		return
	case "ZONE_CHANGE":
		p.Zone = at(split(rest), 2)
		return
	case "SPELL_SUMMON":
		if f := split(rest); isPlayer(at(f, 1)) {
			p.owners[at(f, 5)] = f[1]
		}
		return
	case "ENCOUNTER_START":
		f := split(rest)
		t, ok := stampMs(stamp, p.year)
		p.cur = nil
		if size := num(at(f, 4)); ok && size >= 10 { // solo bandas
			p.cur = &open{Fight: Fight{ID: t, Enc: int(num(at(f, 1))), Boss: at(f, 2), Size: int(size), Instance: p.Zone}, units: map[string]*unit{}}
		}
		return
	}
	if p.cur == nil {
		return
	}
	if ev != "ENCOUNTER_END" && !strings.HasPrefix(ev, "S") && !strings.HasPrefix(ev, "R") && !strings.HasPrefix(ev, "D") && ev != "UNIT_DIED" && ev != "ENVIRONMENTAL_DAMAGE" {
		return
	}
	if strings.HasPrefix(ev, "SPELL_AURA") || strings.HasSuffix(ev, "ENERGIZE") || ev == "SWING_DAMAGE_LANDED" {
		return
	}
	t, ok := stampMs(stamp, p.year)
	if !ok {
		return
	}
	f := split(rest)
	if ev == "ENCOUNTER_END" {
		o := p.cur
		p.cur = nil
		if fight := o.close(t, at(f, 5) == "1"); fight != nil {
			done(fight)
		}
		return
	}
	p.event(line{t, ev, f})
}

// owner: el jugador detrás de una unidad (él mismo o el dueño de la mascota).
func (p *Parser) owner(guid string) string {
	if isPlayer(guid) {
		return guid
	}
	return p.owners[guid]
}

func (p *Parser) event(l line) {
	o, f := p.cur, l.f
	src, sf, dst, df := at(f, 1), at(f, 3), at(f, 5), at(f, 7)
	who := func(guid, name, flag string) *unit { // un jugador del grupo
		if !isPlayer(guid) {
			return nil
		}
		if !inGroup(flag) {
			return nil
		}
		u := o.unit(guid, p.name(name))
		u.flagged = true
		return u
	}
	me, target := who(src, at(f, 2), sf), who(dst, at(f, 6), df)

	switch l.ev {
	case "UNIT_DIED":
		// Con 1 al final es un fingido (Fingir muerte).
		if target != nil && target.deadAt == 0 && at(f, 9) != "1" {
			target.Deaths++
			target.deadAt = l.t
			if target.last > 0 {
				target.ActMs += min(max(0, l.t-target.last), maxGap)
			}
		}
		return
	case "SPELL_ABSORBED":
		guid, flag, n := absorbed(f)
		if isPlayer(guid) && inGroup(flag) {
			o.unit(guid, "").Heal += n
			o.tick(&o.hea, l.t, n)
		}
		return
	case "SPELL_INTERRUPT":
		if me != nil {
			me.Kicks++
		}
		return
	case "SPELL_DISPEL":
		if me != nil {
			me.Dispels++
		}
		return
	}

	if me != nil {
		switch l.ev {
		case "SPELL_CAST_SUCCESS", "SPELL_CAST_START", "SWING_DAMAGE", "SWING_MISSED", "RANGE_DAMAGE", "RANGE_MISSED":
			// Un proyectil o un golpe ya lanzado puede caer después de la muerte: revivir es volver a lanzar algo.
			if me.deadAt == 0 || strings.HasPrefix(l.ev, "SPELL_CAST") && l.t-me.deadAt > 3000 {
				me.action(l.t)
			}
		}
	}
	if (l.ev == "SWING_DAMAGE" || l.ev == "SWING_MISSED") && target != nil && isNPC(sf) && isFoe(sf) {
		target.swings++
		if at(f, 2) == o.Boss {
			target.bossHits++
		}
	}

	switch l.ev {
	case "SWING_DAMAGE", "RANGE_DAMAGE", "SPELL_DAMAGE", "SPELL_PERIODIC_DAMAGE", "DAMAGE_SHIELD", "DAMAGE_SPLIT", "ENVIRONMENTAL_DAMAGE":
		s, info, own := suffix(f, l.ev)
		n := damage(f, s)
		if isPlayer(own) && !isPlayer(info) {
			p.owners[info] = own
		}
		if target != nil {
			target.Taken += n
			if info == dst && l.ev != "ENVIRONMENTAL_DAMAGE" {
				target.maxHP = max(target.maxHP, num(at(f, prefixEnd(l.ev)+3)))
			}
			if l.ev != "SWING_DAMAGE" && l.ev != "ENVIRONMENTAL_DAMAGE" && !isPlayer(src) {
				switch avoidable[o.Enc][num(at(f, 9))] {
				case everyone:
					target.avoidAll += n
				case notTanks:
					target.avoidNT += n
				}
			}
			return
		}
		if isFoe(df) && !isPlayer(dst) && inGroup(sf) {
			if g := p.owner(src); g != "" {
				o.unit(g, "").Damage += n
				o.tick(&o.dmg, l.t, n)
			}
		}
	case "SPELL_HEAL", "SPELL_PERIODIC_HEAL":
		s, info, own := suffix(f, l.ev)
		if isPlayer(own) && !isPlayer(info) {
			p.owners[info] = own
		}
		if g := p.owner(src); g != "" && inGroup(sf) && inGroup(df) {
			good, over := heal(f, s)
			u := o.unit(g, "")
			u.Heal += good
			o.tick(&o.hea, l.t, good)
			u.Over += over
		}
	}
}

// name: en WoW Forever el registro pone «Nombre-Apellido-Reino-US» y se muestra «Nombre Apellido»;
// en los demás, «Nombre-Reino-US» → «Nombre-Reino».
func (p *Parser) name(s string) string {
	parts := strings.Split(s, "-")
	if n := len(parts); n > 1 && len(parts[n-1]) == 2 && strings.ToUpper(parts[n-1]) == parts[n-1] {
		parts = parts[:n-1] // región
	}
	if p.Forever {
		if len(parts) >= 3 {
			return parts[0] + " " + parts[1]
		}
		return parts[0]
	}
	return strings.Join(parts, "-")
}
