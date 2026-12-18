package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"solakaka-sm809pro/internal/sm809pro"
)

func openTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "config", "store.json"), filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func TestOpenCreatesOneValidProfile(t *testing.T) {
	s, _ := openTestStore(t)
	snap := s.Snapshot()
	if snap.SchemaVersion != SchemaVersion || len(snap.Profiles) != 1 {
		t.Fatalf("store = %+v", snap)
	}
	p := snap.Profiles[0]
	if p.Name != "Default" || p.Buttons != sm809pro.DefaultButtons() {
		t.Fatalf("defaults not used: %+v", p)
	}
	if snap.Settings.LastSequence != 1 || snap.Settings.Theme != "system" {
		t.Fatalf("settings = %+v", snap.Settings)
	}
}

func TestSchema1ProfileMigratesTo18ButtonsAndCapturedLighting(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "store.json")
	backupDir := filepath.Join(dir, "backups")
	cfg := sm809pro.DefaultProfileConfig(0x11)
	old := map[string]any{
		"schemaVersion": 1,
		"profiles": []any{map[string]any{
			"id":          "default",
			"name":        "Default",
			"buttons":     cfg.Buttons[:16],
			"performance": cfg.Performance,
			"lighting":    map[string]any{"mode": 9},
		}},
		"settings": Settings{ActiveProfile: "default", Theme: "system", LastSequence: 1},
	}
	raw, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(storePath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(storePath, backupDir)
	if err != nil {
		t.Fatal(err)
	}
	snap := s.Snapshot()
	if snap.SchemaVersion != SchemaVersion {
		t.Fatalf("schema = %d, want %d", snap.SchemaVersion, SchemaVersion)
	}
	p := snap.Profiles[0]
	defs := sm809pro.DefaultButtons()
	if p.Buttons[16] != defs[16] || p.Buttons[17] != defs[17] {
		t.Fatalf("buttons 17/18 = %+v / %+v, want the captured defaults", p.Buttons[16], p.Buttons[17])
	}
	if p.Buttons[0] != defs[0] || p.Buttons[11] != defs[11] {
		t.Fatalf("existing button assignments changed: %+v", p.Buttons)
	}
	// Mode 9 was the web-driver's "Green"; the captured firmware uses mode 15
	// (Always on) with the colour.
	if p.Lighting.Mode != 15 || p.Lighting.Color != "#00ff00" ||
		p.Lighting.BrightnessSpeed != sm809pro.DefaultLightingBrightnessSpeed ||
		p.Lighting.Direction != sm809pro.DefaultLightingDirection {
		t.Fatalf("lighting = %+v", p.Lighting)
	}
}

func TestSchema2PowerDownIsNormalizedAndLegacyLODIsDropped(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "store.json")
	backupDir := filepath.Join(dir, "backups")
	cfg := sm809pro.DefaultProfileConfig(0x11)
	cfg.Performance.SleepMinutes = 6
	perf := map[string]any{}
	perfRaw, err := json.Marshal(cfg.Performance)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(perfRaw, &perf); err != nil {
		t.Fatal(err)
	}
	perf["sleepMinutes"] = 6
	perf["lod"] = 2
	old := map[string]any{
		"schemaVersion": 2,
		"profiles": []any{map[string]any{
			"id":          "default",
			"name":        "Default",
			"buttons":     cfg.Buttons,
			"performance": perf,
			"lighting":    cfg.Lighting,
		}},
		"settings": Settings{ActiveProfile: "default", Theme: "system", LastSequence: 1},
	}
	raw, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(storePath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(storePath, backupDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Snapshot().SchemaVersion; got != SchemaVersion {
		t.Fatalf("schema = %d, want %d", got, SchemaVersion)
	}
	p := s.Snapshot().Profiles[0]
	if p.Performance.SleepMinutes != 5 {
		t.Fatalf("legacy 6-minute interval = %d, want nearest option 5", p.Performance.SleepMinutes)
	}
	if _, err := s.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), `"lod"`) {
		t.Fatalf("saved profile still serializes the removed LOD field: %s", saved)
	}
}

func TestLightingZeroBytesArePreserved(t *testing.T) {
	s, dir := openTestStore(t)
	p := s.Snapshot().Profiles[0]
	want := sm809pro.LightingConfig{Mode: 15, Color: "#112233", BrightnessSpeed: 0, Direction: 0}
	p.Lighting = want
	if _, err := s.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(filepath.Join(dir, "config", "store.json"), filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Snapshot().Profiles[0].Lighting; got != want {
		t.Fatalf("lighting = %+v, want %+v", got, want)
	}
}

func TestSaveRejectsLockedPrimaryButtonChange(t *testing.T) {
	s, _ := openTestStore(t)
	p := s.Snapshot().Profiles[0]
	p.Buttons[11] = sm809pro.Button{Kind: sm809pro.KindMouse, Code: [3]int{16, 8, 0}}
	if _, err := s.SaveProfile(p); err == nil {
		t.Fatal("saved a profile with the left primary click reassigned")
	}
}

func TestProfileCRUDAndMacroRoundTrip(t *testing.T) {
	s, _ := openTestStore(t)
	created, err := s.Create("Second")
	if err != nil {
		t.Fatal(err)
	}
	created.Macros = []sm809pro.Macro{{
		ID: "m1", Name: "Copy", ExecuteType: 2, RepeatCount: 2,
		Events: []sm809pro.MacroEvent{
			{Type: "keydown", Code: 6, Delay: 0, Index: 0},
			{Type: "keyup", Code: 6, Delay: 50, Index: 1},
		},
	}}
	created.Buttons[0] = sm809pro.Button{Kind: sm809pro.KindMacro, MacroID: "m1"}
	saved, err := s.SaveProfile(created)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Macros) != 1 || saved.Buttons[0].Kind != sm809pro.KindMacro {
		t.Fatalf("saved = %+v", saved)
	}
	exported, err := s.Export(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if exported.Format != ProfileExportFormat || exported.Profile.Macros[0].Name != "Copy" {
		t.Fatalf("export = %+v", exported)
	}
	if err := s.SetActive(created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Rename(created.ID, "Renamed"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(created.ID); err != nil {
		t.Fatal(err)
	}
	if len(s.Snapshot().Profiles) != 1 {
		t.Fatal("delete left the wrong number of profiles")
	}
}

func TestImportAssignsNewIDAndNames(t *testing.T) {
	s, _ := openTestStore(t)
	p := s.Snapshot().Profiles[0]
	raw, err := s.Export(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Import the same profile twice: both names must be unique and both IDs new.
	for i := 0; i < 2; i++ {
		imported, err := s.Import([]byte(mustJSON(t, raw)))
		if err != nil {
			t.Fatal(err)
		}
		if imported.ID == p.ID {
			t.Fatal("import reused the source profile ID")
		}
	}
	snap := s.Snapshot()
	if len(snap.Profiles) != 3 {
		t.Fatalf("profiles after imports = %d", len(snap.Profiles))
	}
	seen := map[string]bool{}
	for _, pr := range snap.Profiles {
		if seen[strings.ToLower(pr.Name)] {
			t.Fatalf("duplicate profile name after import: %q", pr.Name)
		}
		seen[strings.ToLower(pr.Name)] = true
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	return marshalForTest(t, v)
}

func TestValidateRejectsUnsupportedPollingRate(t *testing.T) {
	s, _ := openTestStore(t)
	p := s.Snapshot().Profiles[0]
	p.Performance.PollingRateHz = 3000
	if _, err := s.SaveProfile(p); err == nil {
		t.Fatal("invalid polling rate saved")
	}
}

func TestReserveSequencesPersistsHighWaterMark(t *testing.T) {
	s, dir := openTestStore(t)
	first, err := s.ReserveSequences(3)
	if err != nil {
		t.Fatal(err)
	}
	if first != 2 {
		t.Fatalf("first sequence = %d, want 2", first)
	}
	if s.Snapshot().Settings.LastSequence != 4 {
		t.Fatalf("high-water = %d, want 4", s.Snapshot().Settings.LastSequence)
	}
	reopened, err := Open(filepath.Join(dir, "config", "store.json"), filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	first, err = reopened.ReserveSequences(1)
	if err != nil {
		t.Fatal(err)
	}
	if first != 5 {
		t.Fatalf("sequence after reopen = %d, want 5", first)
	}
}

func TestJournalMergePreservesOtherGroups(t *testing.T) {
	dir := t.TempDir()
	j, err := OpenJournal(filepath.Join(dir, "last-written.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := j.Merge("device-a", "p1", "Profile", OutcomeAcknowledged, map[string]string{"keys": "sig-k", "light": "sig-l"}); err != nil {
		t.Fatal(err)
	}
	if err := j.Merge("device-a", "p1", "Profile", OutcomeAcknowledged, map[string]string{"light": "sig-l2"}); err != nil {
		t.Fatal(err)
	}
	rec, ok := j.Lookup("device-a")
	if !ok {
		t.Fatal("journal record missing")
	}
	if rec.Groups["keys"].Signature != "sig-k" || rec.Groups["light"].Signature != "sig-l2" {
		t.Fatalf("groups = %+v", rec.Groups)
	}
	if rec.Groups["light"].Source != OutcomeAcknowledged {
		t.Fatalf("source = %q", rec.Groups["light"].Source)
	}
	if _, ok := j.Lookup("unknown"); ok {
		t.Fatal("unknown device returned a record")
	}
}

func TestBackupAndRestore(t *testing.T) {
	s, _ := openTestStore(t)
	created, err := s.Create("Before backup")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Backup("test"); err != nil {
		t.Fatal(err)
	}
	backups, err := s.Backups()
	if err != nil || len(backups) == 0 {
		t.Fatalf("backups = %v, %v", backups, err)
	}
	if err := s.Delete(created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RestoreBackup(backups[0].Name); err != nil {
		t.Fatal(err)
	}
	if len(s.Snapshot().Profiles) != 2 {
		t.Fatal("restore did not bring the deleted profile back")
	}
}

func marshalForTest(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
