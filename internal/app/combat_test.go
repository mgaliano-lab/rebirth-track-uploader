package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mgaliano-lab/rebirth-track-uploader/internal/state"
)

func TestSyncCombat(t *testing.T) {
	a, addons := newAddonApp(t, "http://127.0.0.1:1", false)
	dir := filepath.Join(addons, "RebirthTrack")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "RebirthTrack.toc"), []byte("## Version: 1\n"), 0o600)
	logsDir := filepath.Join(addons, "..", "..", "Logs")
	os.MkdirAll(logsDir, 0o755)
	stamp := func(d time.Duration) string { return time.Now().Add(d).UTC().Format("1/2/2006 15:04:05.000") + "+0" }
	log := stamp(-50*time.Second) + "  ENCOUNTER_START,1084,\"Onyxia\",9,40,249\n" +
		stamp(-40*time.Second) + "  SPELL_CAST_SUCCESS,Player-1-01,\"Brom-Reino-US\",0x514,0x0,0000000000000000,nil,0x80000000,0x80000000,1,\"Grito\",0x1\n" +
		stamp(-10*time.Second) + "  ENCOUNTER_END,1084,\"Onyxia\",9,40,1,40000\n"
	os.WriteFile(filepath.Join(logsDir, "WoWCombatLog-120126_220000.txt"), []byte(log), 0o600)
	lua := filepath.Join(dir, "Combat.lua")

	a.SyncCombat()
	if _, err := os.Stat(lua); err == nil {
		t.Fatal("sin vincular no lee nada")
	}
	before := time.Now().Add(-time.Hour)
	a.Store.Update(func(s *state.State) { s.Token, s.ConsentAt = "x", &before })
	a.SyncCombat()
	b, _ := os.ReadFile(lua)
	if !strings.Contains(string(b), "Brom-Reino") {
		t.Fatalf("Combat.lua: %s", b)
	}
	if st := a.CombatStatus(); !st.On || st.At == nil || len(st.Wows) != 1 || len(st.Wows[0].Fights) != 1 {
		t.Fatalf("%+v", st)
	}
	os.Remove(lua) // se reinstaló el addon: lo vuelve a dejar aunque no haya nada nuevo
	a.SyncCombat()
	if _, err := os.Stat(lua); err != nil {
		t.Fatal(err)
	}
	a.SetCombat(false)
	b, _ = os.ReadFile(lua)
	if strings.Contains(string(b), "Brom") || a.CombatStatus().On || len(a.CombatStatus().Wows) != 0 {
		t.Fatalf("apagado sigue: %s", b)
	}
	a.SyncCombat()
	if len(a.CombatStatus().Wows) != 0 {
		t.Fatal("apagado no lee")
	}
}
