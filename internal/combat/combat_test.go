package combat

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Registro inventado con el formato de WoW Forever: una banda de 6 contra Onyxia (100 s).
type fake struct {
	b    strings.Builder
	base time.Time
}

const (
	raidF = "0x514"
	foeF  = "0xa48"
	petF  = "0x1114"
	ony   = `Creature-0-1-249-1-10184-0000000001,"Onyxia",` + foeF + `,0x80000000`
	none  = `0000000000000000,nil,0x80000000,0x80000000`
)

func (k *fake) at(sec float64, s string, args ...any) {
	t := k.base.Add(time.Duration(sec * float64(time.Second)))
	k.b.WriteString(t.Format("1/2/2006 15:04:05.000") + "-3  " + fmt.Sprintf(s, args...) + "\r\n")
}

func who(id int, name string) string {
	return fmt.Sprintf(`Player-1-%08d,"%s-Reino-US",%s,0x80000000`, id, name, raidF)
}

// adv es el bloque avanzado: unidad, dueño, vida, vida máxima… y posición.
func adv(guid, owner string, maxHP int) string {
	return fmt.Sprintf("%s,%s,1000,%d,10,10,10,0,0,0,0,50,100,0,-12.50,30.25,2248,3.1415,60", guid, owner, maxHP)
}

func dmg(n int) string { return fmt.Sprintf("%d,%d,-1,4,0,0,0,nil,nil,nil", n, n) }

func newLog() *fake {
	k := &fake{base: time.Date(2026, 12, 1, 22, 0, 0, 0, time.UTC)}
	k.at(-10, "COMBAT_LOG_VERSION,22,ADVANCED_LOG_ENABLED,1,BUILD_VERSION,1.60.1,PROJECT_ID,18")
	k.at(-5, `ZONE_CHANGE,249,"Guarida de Onyxia",9`)
	return k
}

func (k *fake) fight(from float64, secs int, kill int) {
	tank, heal := who(1, "Brom-Escudoroto"), who(2, "Lira-Vientoclaro")
	dps := []string{who(3, "Tarek-Filonegro"), who(4, "Nima-Brasa"), who(5, "Odo-Piedragris")}
	hunter := who(6, "Sela-Arcolargo")
	onyG := "Creature-0-1-249-1-10184-0000000001"
	k.at(from, `ENCOUNTER_START,1084,"Onyxia",9,40,249`)
	k.at(from, `SPELL_SUMMON,%s,Pet-0-1-249-1-99-01,"Colmillo",%s,0x80000000,883,"Llamar mascota",0x1`, hunter, petF)
	for i := 0; i < secs; i += 2 {
		t := from + float64(i)
		k.at(t, `SWING_DAMAGE,%s,%s,%s,%s`, ony, tank, adv("Player-1-00000001", "0000000000000000", 8000), dmg(500))
		k.at(t+.1, `SPELL_CAST_SUCCESS,%s,%s,11567,"Golpe heroico",0x1`, tank, ony)
		k.at(t+.2, `SPELL_CAST_SUCCESS,%s,%s,2050,"Sanar",0x2`, heal, tank)
		k.at(t+.2, `SPELL_HEAL,%s,%s,2050,"Sanar",0x2,%s,600,600,100,0,nil`, heal, tank, adv("Player-1-00000001", "0000000000000000", 8000))
		for n, d := range dps {
			if n == 2 && i >= secs/2 { // Odo muere a la mitad
				if i == secs/2 {
					k.at(t, `UNIT_DIED,%s,%s,0`, none, d)
				}
				continue
			}
			k.at(t+.3, `SPELL_CAST_SUCCESS,%s,%s,133,"Bola de fuego",0x4`, d, ony)
			k.at(t+.4, `SPELL_DAMAGE,%s,%s,133,"Bola de fuego",0x4,%s,%s`, d, ony, adv(onyG, "0000000000000000", 900000), dmg(1000-n*250))
		}
		k.at(t+.4, `SPELL_CAST_SUCCESS,%s,%s,136,"Aliviar mascota",0x8`, hunter, ony)
		// La mascota le pega por su dueña; la línea LANDED repite el golpe y no se cuenta.
		k.at(t+.5, `SWING_DAMAGE,Pet-0-1-249-1-99-01,"Colmillo",%s,0x80000000,%s,%s,%s`, petF, ony, adv(onyG, "0000000000000000", 900000), dmg(300))
		k.at(t+.5, `SWING_DAMAGE_LANDED,Pet-0-1-249-1-99-01,"Colmillo",%s,0x80000000,%s,%s,%s`, petF, ony, adv(onyG, "0000000000000000", 900000), dmg(300))
	}
	// Nima come el aliento; el tanque, un aletazo de frente que no le cuenta.
	k.at(from+10, `SPELL_DAMAGE,%s,%s,1297588,"Aliento",0x4,%s,%s`, ony, dps[1], adv("Player-1-00000004", "0000000000000000", 4000), dmg(4000))
	k.at(from+11, `SPELL_DAMAGE,%s,%s,18435,"Aliento de llamas",0x4,%s,%s`, ony, tank, adv("Player-1-00000001", "0000000000000000", 8000), dmg(3000))
	k.at(from+12, `SPELL_ABSORBED,%s,%s,%s,17,"Palabra de poder: escudo",0x2,250,900,nil`, ony, tank, heal)
	k.at(from+13, `SPELL_INTERRUPT,%s,%s,6552,"Zurrar",0x1,1,"Bola",4`, dps[0], ony)
	k.at(from+float64(secs), `ENCOUNTER_END,1084,"Onyxia",9,40,%d,%d`, kill, secs*1000)
}

func (k *fake) write(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "WoWCombatLog-120126_220000.txt")
	if err := os.WriteFile(p, []byte(k.b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func read(t *testing.T, path string) []*Fight {
	t.Helper()
	var out []*Fight
	if err := NewParser(0, false, "", 2026).Read(path, func(f *Fight) { out = append(out, f) }); err != nil {
		t.Fatal(err)
	}
	return out
}

func find(t *testing.T, f *Fight, name string) Player {
	t.Helper()
	for _, p := range f.Players {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("falta %s en %+v", name, f.Players)
	return Player{}
}

func TestFight(t *testing.T) {
	k := newLog()
	k.fight(0, 100, 1)
	fights := read(t, k.write(t))
	if len(fights) != 1 {
		t.Fatalf("%d peleas", len(fights))
	}
	f := fights[0]
	if f.Boss != "Onyxia" || !f.Kill || f.Ms != 100_000 || f.Instance != "Guarida de Onyxia" || f.Size != 40 || len(f.Players) != 6 {
		t.Fatalf("%+v", f)
	}
	if want := k.base.UnixMilli() + 3*3600_000; f.ID != want { // -3 en el registro
		t.Fatalf("hora %d, quería %d", f.ID, want)
	}
	tank, heal := find(t, f, "Brom Escudoroto"), find(t, f, "Lira Vientoclaro")
	if tank.Role != "t" || tank.Taken != 50*500+3000 || tank.Avoid != 0 || tank.Out != -1 {
		t.Errorf("tanque %+v", tank)
	}
	if heal.Role != "h" || heal.Heal != 50*500+250 || heal.Over != 50*100 {
		t.Errorf("sanadora %+v", heal)
	}
	best, burnt, dead := find(t, f, "Tarek Filonegro"), find(t, f, "Nima Brasa"), find(t, f, "Odo Piedragris")
	if best.Role != "d" || best.Damage != 50_000 || best.Kicks != 1 || best.Score != 100 {
		t.Errorf("mejor %+v", best)
	}
	if burnt.Avoid != 4000 || burnt.Avo != 50 || burnt.Score >= best.Score {
		t.Errorf("comió el aliento %+v", burnt)
	}
	if dead.Deaths != 1 || dead.AliveMs != 50_000 || dead.Sur != 50 || dead.Score >= burnt.Score {
		t.Errorf("murió %+v", dead)
	}
	if pet := find(t, f, "Sela Arcolargo"); pet.Damage != 50*300 {
		t.Errorf("mascota %+v", pet)
	}
}

func TestShortPulls(t *testing.T) {
	k := newLog()
	k.fight(0, 10, 0)  // se resetea: no se guarda
	k.fight(60, 40, 0) // corto: se guarda sin puntaje
	fights := read(t, k.write(t))
	if len(fights) != 1 || fights[0].Kill {
		t.Fatalf("%+v", fights)
	}
	for _, p := range fights[0].Players {
		if p.Score != -1 || p.Role != "" {
			t.Errorf("%+v", p)
		}
	}
	if s := Summaries(fights); len(s) != 0 {
		t.Errorf("promedia peleas sin puntaje: %+v", s)
	}
}

func TestOnlyRaids(t *testing.T) {
	k := newLog()
	k.fight(0, 100, 1)
	p := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(p, []byte(strings.ReplaceAll(k.b.String(), `"Onyxia",9,40,`, `"Onyxia",1,5,`)), 0o600)
	if f := read(t, p); len(f) != 0 {
		t.Fatalf("%+v", f)
	}
}

// La pelea en curso no se pierde ni se cuenta dos veces, aunque la app se cierre en el medio.
func TestUpdateIncremental(t *testing.T) {
	k := newLog()
	k.fight(0, 100, 1)
	k.fight(200, 100, 0)
	all := k.b.String()
	cut := strings.LastIndex(all, "ENCOUNTER_START") + 5000
	p := filepath.Join(t.TempDir(), "log.txt")
	dir := t.TempDir()
	step := func(d *Data, content string, since time.Time, full bool) (int, bool) {
		os.WriteFile(p, []byte(content), 0o600)
		n, read, err := d.Update("_forever_/log.txt", "_forever_", p, int64(len(content)), 2026, since, full)
		if err != nil {
			t.Fatal(err)
		}
		return n, read
	}
	d := Load(dir)
	if n, ok := step(d, all[:cut], time.Time{}, false); n != 1 || !ok {
		t.Fatalf("primera lectura: %d %v", n, ok)
	}
	if n, ok := step(d, all[:cut], time.Time{}, false); n != 0 || ok {
		t.Fatalf("sin cambios: %d %v", n, ok)
	}
	if err := d.Save(dir); err != nil {
		t.Fatal(err)
	}
	d = Load(dir) // se reinició la app
	if n, _ := step(d, all, time.Time{}, false); n != 1 {
		t.Fatalf("la que estaba en curso: %d", n)
	}
	d.Trim(k.base)
	l := d.Fights["_forever_"]
	if len(l) != 2 || l[0].ID < l[1].ID || len(l[0].Players) != 6 {
		t.Fatalf("%+v", l)
	}
	if s := Summaries(l); s[0].Fights != 2 || s[0].Kills != 1 {
		t.Fatalf("%+v", s[0])
	}
	if n, _ := step(d, all, time.Time{}, true); n != 0 || len(d.Fights["_forever_"]) != 2 {
		t.Fatalf("importar no duplica: %d", n)
	}
	if !d.Trim(k.base.Add(Keep+24*time.Hour)) || len(d.Fights["_forever_"]) != 0 {
		t.Fatal("no descartó lo viejo")
	}

	// Lo anterior al consentimiento no se guarda hasta que el usuario importa el registro.
	d = Empty()
	after := k.base.Add(200 * time.Second)
	if n, _ := step(d, all, after.Add(3*time.Hour), false); n != 1 {
		t.Fatalf("desde el consentimiento: %d", n)
	}
	if n, _ := step(d, all, time.Time{}, true); n != 1 {
		t.Fatalf("importado: %d", n)
	}
}

func TestLua(t *testing.T) {
	k := newLog()
	k.fight(0, 100, 1)
	f := read(t, k.write(t))
	f[0].Boss = `Ony"xia;\ ]]` + "\n"
	s := string(Lua(f))
	if !strings.Contains(s, `;1084;Ony xia   ]] ;Guarida de Onyxia;40;100;1;1;2;`) || !strings.Contains(s, `"Tarek Filonegro;d;1;1;100;100;100;100;100"`) {
		t.Fatal(s)
	}
	if strings.Count(s, "{") != strings.Count(s, "}") {
		t.Fatal("llaves")
	}
}

func TestNamesAndTimes(t *testing.T) {
	forever, classic := &Parser{Forever: true}, &Parser{}
	for _, c := range []struct {
		p        *Parser
		in, want string
	}{
		{forever, "Brom-Escudoroto-Reino-US", "Brom Escudoroto"},
		{forever, "Brom-Escudoroto-Reino", "Brom Escudoroto"},
		{forever, "Brom-Reino-US", "Brom"},
		{classic, "Brom-Reino-US", "Brom-Reino"},
		{classic, "Brom-Reino", "Brom-Reino"},
	} {
		if got := c.p.name(c.in); got != c.want {
			t.Errorf("%s: %q, quería %q", c.in, got, c.want)
		}
	}
	want := time.Date(2026, 4, 5, 23, 6, 7, 89e6, time.UTC).UnixMilli()
	if got, ok := stampMs("4/5/2026 20:06:07.089-3", 0); !ok || got != want {
		t.Errorf("%d", got)
	}
	if _, ok := stampMs("4/5 20:06:07.089", 2026); !ok {
		t.Error("sin año")
	}
	if _, ok := stampMs("basura", 2026); ok {
		t.Error("basura")
	}
}

// Los tramos del gráfico: todo lo que pasó está en alguno, son a lo sumo 60 y el último puede ser más corto.
func TestBins(t *testing.T) {
	o := &open{Fight: Fight{ID: 1000}}
	for i := range int64(125) {
		o.tick(&o.dmg, 1000+i*1000, 300)
	}
	o.tick(&o.dmg, 0, 300)         // un golpe de antes del inicio cae en el primero
	o.tick(&o.dmg, 1<<50, 1)       // una hora mal leída no cuenta
	got := bins(o.dmg, 125_000, 3) // 41 tramos de 3 s y uno de 2 s
	if len(got) != 42 || got[0] != 400 || got[1] != 300 || got[41] != 300 {
		t.Fatalf("tramos: %v", got)
	}
	if e := bins(nil, 20_000, 1); len(e) != 20 || e[19] != 0 {
		t.Fatalf("sin sanación: %v", e)
	}
}
