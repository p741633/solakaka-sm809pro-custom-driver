// Package store manages the versioned local profile database, exports,
// backups and the sequence high-water mark. It never talks to hardware.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"solakaka-sm809pro/internal/sm809pro"
)

const (
	// Schema 2 added the 18-button SM809 Pro layout and the captured lighting
	// colour/brightness-speed/direction fields. Schema 3 removes the
	// unsupported LOD field and restricts the power-down interval to the
	// captured options. Older files are migrated on load, import and backup
	// restore.
	SchemaVersion       = 3
	ProfileExportFormat = "solakaka-sm809pro-profile"
	ProfileExportSchema = 3
	MaxBackups          = 30
	MaxNameRunes        = 80
)

var (
	ErrNotFound  = errors.New("profile not found")
	ErrNameTaken = errors.New("profile name is already in use")
	ErrLast      = errors.New("the last profile cannot be deleted")
)

// Profile is one local configuration. It is an app-side profile, not an
// onboard mouse profile, and selecting it never writes to the device.
type Profile struct {
	ID          string                               `json:"id"`
	Name        string                               `json:"name"`
	Buttons     [sm809pro.NumButtons]sm809pro.Button `json:"buttons"`
	Macros      []sm809pro.Macro                     `json:"macros,omitempty"`
	Performance sm809pro.PerformanceConfig           `json:"performance"`
	Lighting    sm809pro.LightingConfig              `json:"lighting"`
	CreatedAt   time.Time                            `json:"createdAt"`
	UpdatedAt   time.Time                            `json:"updatedAt"`
}

// Config returns the protocol-level view used by validation and encoders.
func (p Profile) Config() sm809pro.ProfileConfig {
	cfg := sm809pro.ProfileConfig{
		Buttons:     p.Buttons,
		Macros:      p.Macros,
		Performance: p.Performance,
		Lighting:    p.Lighting,
	}
	return cfg.Clone()
}

// SetConfig replaces the protocol-level fields.
func (p *Profile) SetConfig(c sm809pro.ProfileConfig) {
	cp := c.Clone()
	p.Buttons = cp.Buttons
	p.Macros = cp.Macros
	p.Performance = cp.Performance
	p.Lighting = cp.Lighting
}

// Settings holds app selections. Theme is client-side in presentation but
// persisted for convenience. LastSequence is the rolling command sequence
// high-water mark.
type Settings struct {
	ActiveProfile  string `json:"activeProfile"`
	SelectedDevice string `json:"selectedDevice,omitempty"`
	Theme          string `json:"theme,omitempty"`
	LastSequence   int    `json:"lastSequence"`
}

// Data is the entire versioned store file.
type Data struct {
	SchemaVersion int       `json:"schemaVersion"`
	Profiles      []Profile `json:"profiles"`
	Settings      Settings  `json:"settings"`
}

// ProfileExport is the portable single-profile format.
type ProfileExport struct {
	Format        string  `json:"format"`
	SchemaVersion int     `json:"schemaVersion"`
	Profile       Profile `json:"profile"`
}

// BackupInfo describes one full-store backup.
type BackupInfo struct {
	Name     string    `json:"name"`
	Reason   string    `json:"reason,omitempty"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// Store is a concurrency-safe, atomically saved profile database.
type Store struct {
	mu        sync.RWMutex
	path      string
	backupDir string
	data      Data
}

// Open loads the store, creating it with one vendor-default profile if it does
// not exist. Malformed or unsupported files are left untouched.
func Open(path, backupDir string) (*Store, error) {
	if path == "" || backupDir == "" {
		return nil, errors.New("store: path and backup directory are required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("store: cannot create config directory: %w", err)
	}
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return nil, fmt.Errorf("store: cannot create backup directory: %w", err)
	}
	s := &Store{path: path, backupDir: backupDir}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("store: %s is not valid JSON: %w", path, err)
		}
		if err := validateData(&s.data); err != nil {
			return nil, fmt.Errorf("store: %s: %w", path, err)
		}
	case os.IsNotExist(err):
		if err := s.initialize(); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("store: cannot read %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) initialize() error {
	now := time.Now().UTC()
	profile := newProfile("default", "Default", now)
	s.data = Data{
		SchemaVersion: SchemaVersion,
		Profiles:      []Profile{profile},
		Settings:      Settings{ActiveProfile: profile.ID, Theme: "system", LastSequence: 1},
	}
	return s.writeLocked()
}

func newProfile(id, name string, now time.Time) Profile {
	cfg := sm809pro.DefaultProfileConfig(0x11)
	return Profile{
		ID: id, Name: name,
		Buttons: cfg.Buttons, Macros: cfg.Macros,
		Performance: cfg.Performance, Lighting: cfg.Lighting,
		CreatedAt: now, UpdatedAt: now,
	}
}

func validateName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("profile name is empty")
	}
	if utf8.RuneCountInString(name) > MaxNameRunes {
		return fmt.Errorf("profile name is longer than %d characters", MaxNameRunes)
	}
	if strings.ContainsAny(name, "\r\n\t\x00") {
		return errors.New("profile name contains control characters")
	}
	return nil
}

func validateProfile(p *Profile) error {
	if p == nil {
		return errors.New("empty profile")
	}
	if strings.TrimSpace(p.ID) == "" {
		return errors.New("profile ID is empty")
	}
	if err := validateName(p.Name); err != nil {
		return err
	}
	cfg := p.Config()
	if err := sm809pro.ValidateLocal(cfg); err != nil {
		return err
	}
	p.SetConfig(cfg)
	return nil
}

func validateData(d *Data) error {
	if err := migrateData(d); err != nil {
		return err
	}
	if len(d.Profiles) == 0 {
		return errors.New("store contains no profiles")
	}
	ids := map[string]bool{}
	names := map[string]bool{}
	for i := range d.Profiles {
		p := &d.Profiles[i]
		if err := validateProfile(p); err != nil {
			return fmt.Errorf("profile %q: %w", p.Name, err)
		}
		if ids[p.ID] {
			return fmt.Errorf("duplicate profile id %q", p.ID)
		}
		if names[strings.ToLower(p.Name)] {
			return fmt.Errorf("duplicate profile name %q", p.Name)
		}
		ids[p.ID] = true
		names[strings.ToLower(p.Name)] = true
	}
	if d.Settings.ActiveProfile == "" || !ids[d.Settings.ActiveProfile] {
		return errors.New("active profile does not exist")
	}
	switch d.Settings.Theme {
	case "":
		d.Settings.Theme = "system"
	case "system", "dark", "light":
	default:
		return fmt.Errorf("unsupported theme %q", d.Settings.Theme)
	}
	if d.Settings.LastSequence < 1 || d.Settings.LastSequence > 255 {
		d.Settings.LastSequence = 1
	}
	return nil
}

// migrateProfile fills fields that older schemas could not contain. Buttons
// 17 and 18 did not exist in schema 1; they are filled with the captured
// defaults. Lighting modes 8/9/10 (the web-driver red/green/blue aliases) are
// converted to the Windows-application Always-on mode 15 with that colour.
// Every schema also replaces a power-down interval that this build no longer
// offers with the closest supported option.
func migrateProfile(p *Profile, legacyButtons bool) {
	if legacyButtons {
		defs := sm809pro.DefaultButtons()
		for i := 16; i < len(p.Buttons); i++ {
			if p.Buttons[i].Kind == "" && p.Buttons[i].Code == [3]int{} {
				p.Buttons[i] = defs[i]
			}
		}
		p.Lighting = sm809pro.MigrateLighting(p.Lighting)
	}
	p.Performance.SleepMinutes = sm809pro.NormalizeSleepMinutes(p.Performance.SleepMinutes)
}

func migrateData(d *Data) error {
	switch d.SchemaVersion {
	case 1:
		for i := range d.Profiles {
			migrateProfile(&d.Profiles[i], true)
		}
		d.SchemaVersion = SchemaVersion
	case 2:
		for i := range d.Profiles {
			migrateProfile(&d.Profiles[i], false)
		}
		d.SchemaVersion = SchemaVersion
	case SchemaVersion:
		// Already current; do not reinterpret valid zero lighting bytes.
	default:
		return fmt.Errorf("unsupported schema version %d (this build supports 1, 2 and %d)", d.SchemaVersion, SchemaVersion)
	}
	return nil
}

// Snapshot returns a deep copy of the store data.
func (s *Store) Snapshot() Data {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneData(s.data)
}

func cloneData(d Data) Data {
	out := d
	out.Profiles = make([]Profile, len(d.Profiles))
	for i := range d.Profiles {
		out.Profiles[i] = cloneProfile(d.Profiles[i])
	}
	return out
}

func cloneProfile(p Profile) Profile {
	out := p
	out.Macros = make([]sm809pro.Macro, len(p.Macros))
	for i, m := range p.Macros {
		out.Macros[i] = m
		out.Macros[i].Events = append([]sm809pro.MacroEvent(nil), m.Events...)
	}
	return out
}

// Profile returns a copy of one profile.
func (s *Store) Profile(id string) (Profile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.data.Profiles {
		if p.ID == id {
			return cloneProfile(p), true
		}
	}
	return Profile{}, false
}

// ActiveProfile returns the selected profile.
func (s *Store) ActiveProfile() (Profile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.data.Profiles {
		if p.ID == s.data.Settings.ActiveProfile {
			return cloneProfile(p), true
		}
	}
	return Profile{}, false
}

// Create adds a profile with vendor defaults.
func (s *Store) Create(name string) (Profile, error) {
	name = strings.TrimSpace(name)
	if err := validateName(name); err != nil {
		return Profile{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nameTakenLocked(name, "") {
		return Profile{}, ErrNameTaken
	}
	p := newProfile(newID(), name, time.Now().UTC())
	if err := validateProfile(&p); err != nil {
		return Profile{}, err
	}
	s.data.Profiles = append(s.data.Profiles, p)
	if s.data.Settings.ActiveProfile == "" {
		s.data.Settings.ActiveProfile = p.ID
	}
	return cloneProfile(p), s.writeLocked()
}

// SaveProfile replaces the editable fields of an existing profile. It never
// writes to a device.
func (s *Store) SaveProfile(p Profile) (Profile, error) {
	if err := validateProfile(&p); err != nil {
		return Profile{}, err
	}
	p.Name = strings.TrimSpace(p.Name)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Profiles {
		existing := &s.data.Profiles[i]
		if existing.ID != p.ID {
			continue
		}
		if s.nameTakenLocked(p.Name, p.ID) {
			return Profile{}, ErrNameTaken
		}
		p.CreatedAt = existing.CreatedAt
		p.UpdatedAt = time.Now().UTC()
		*existing = cloneProfile(p)
		return cloneProfile(p), s.writeLocked()
	}
	return Profile{}, ErrNotFound
}

// Rename changes only a profile's name.
func (s *Store) Rename(id, name string) (Profile, error) {
	name = strings.TrimSpace(name)
	if err := validateName(name); err != nil {
		return Profile{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Profiles {
		p := &s.data.Profiles[i]
		if p.ID != id {
			continue
		}
		if s.nameTakenLocked(name, id) {
			return Profile{}, ErrNameTaken
		}
		p.Name = name
		p.UpdatedAt = time.Now().UTC()
		return cloneProfile(*p), s.writeLocked()
	}
	return Profile{}, ErrNotFound
}

// Duplicate copies a profile under a new name and ID.
func (s *Store) Duplicate(id, name string) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src, ok := s.profileLocked(id)
	if !ok {
		return Profile{}, ErrNotFound
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = s.uniqueNameLocked(src.Name)
	}
	if err := validateName(name); err != nil {
		return Profile{}, err
	}
	if s.nameTakenLocked(name, "") {
		return Profile{}, ErrNameTaken
	}
	now := time.Now().UTC()
	p := cloneProfile(src)
	p.ID = newID()
	p.Name = name
	p.CreatedAt, p.UpdatedAt = now, now
	if err := validateProfile(&p); err != nil {
		return Profile{}, err
	}
	s.data.Profiles = append(s.data.Profiles, p)
	return cloneProfile(p), s.writeLocked()
}

// Delete removes a profile unless it is the last one, after a local backup.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.data.Profiles {
		if s.data.Profiles[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrNotFound
	}
	if len(s.data.Profiles) == 1 {
		return ErrLast
	}
	if _, err := s.backupLocked("pre-delete"); err != nil {
		return err
	}
	s.data.Profiles = append(s.data.Profiles[:idx], s.data.Profiles[idx+1:]...)
	if s.data.Settings.ActiveProfile == id {
		s.data.Settings.ActiveProfile = s.data.Profiles[0].ID
	}
	return s.writeLocked()
}

// Reset restores a profile to the vendor defaults after a local backup. It is
// a local operation and is not applied until the user explicitly writes.
func (s *Store) Reset(id string) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Profiles {
		p := &s.data.Profiles[i]
		if p.ID != id {
			continue
		}
		if _, err := s.backupLocked("pre-reset"); err != nil {
			return Profile{}, err
		}
		now := time.Now().UTC()
		cfg := sm809pro.DefaultProfileConfig(0x11)
		p.SetConfig(cfg)
		p.UpdatedAt = now
		if err := validateProfile(p); err != nil {
			return Profile{}, err
		}
		return cloneProfile(*p), s.writeLocked()
	}
	return Profile{}, ErrNotFound
}

// SetActive selects the local profile. It does not write the device.
func (s *Store) SetActive(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.profileLocked(id); !ok {
		return ErrNotFound
	}
	s.data.Settings.ActiveProfile = id
	return s.writeLocked()
}

// SetSelectedDevice remembers which HID device is selected.
func (s *Store) SetSelectedDevice(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Settings.SelectedDevice = id
	return s.writeLocked()
}

// SetTheme persists the UI theme preference.
func (s *Store) SetTheme(theme string) error {
	switch theme {
	case "system", "dark", "light":
	default:
		return fmt.Errorf("store: unsupported theme %q", theme)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Settings.Theme = theme
	return s.writeLocked()
}

// ReserveSequences reserves n rolling sequence values and persists the new
// high-water mark before the caller sends any packet. It returns the first
// value to use. This makes a crash unable to immediately repeat a command.
func (s *Store) ReserveSequences(n int) (int, error) {
	if n < 0 {
		return 0, errors.New("store: negative sequence reservation")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	first, newLast := sm809pro.ReserveSequences(s.data.Settings.LastSequence, n)
	if n > 0 {
		s.data.Settings.LastSequence = newLast
		if err := s.writeLocked(); err != nil {
			return 0, err
		}
	}
	return first, nil
}

// Export returns a portable single-profile object.
func (s *Store) Export(id string) (ProfileExport, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.profileLocked(id)
	if !ok {
		return ProfileExport{}, ErrNotFound
	}
	return ProfileExport{Format: ProfileExportFormat, SchemaVersion: ProfileExportSchema, Profile: cloneProfile(p)}, nil
}

// Import adds a profile from a portable export. A new ID is assigned and a
// colliding name gets a numeric suffix.
func (s *Store) Import(raw []byte) (Profile, error) {
	var in ProfileExport
	if err := json.Unmarshal(raw, &in); err != nil {
		return Profile{}, fmt.Errorf("store: import is not valid JSON: %w", err)
	}
	if in.Format != ProfileExportFormat {
		return Profile{}, fmt.Errorf("store: unsupported import format %q", in.Format)
	}
	if in.SchemaVersion < 1 || in.SchemaVersion > ProfileExportSchema {
		return Profile{}, fmt.Errorf("store: unsupported import schema version %d", in.SchemaVersion)
	}
	migrateProfile(&in.Profile, in.SchemaVersion == 1)
	if err := validateProfile(&in.Profile); err != nil {
		return Profile{}, fmt.Errorf("store: imported profile: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	name := strings.TrimSpace(in.Profile.Name)
	if s.nameTakenLocked(name, "") {
		name = s.uniqueNameLocked(name)
	}
	now := time.Now().UTC()
	p := cloneProfile(in.Profile)
	p.ID = newID()
	p.Name = name
	p.CreatedAt, p.UpdatedAt = now, now
	if err := validateProfile(&p); err != nil {
		return Profile{}, err
	}
	s.data.Profiles = append(s.data.Profiles, p)
	return cloneProfile(p), s.writeLocked()
}

// ImportProfile adds a decoded or otherwise constructed profile. It is used by
// the explicit "read settings from the mouse" workflow, which has already
// decoded and validated the data.
func (s *Store) ImportProfile(p Profile) (Profile, error) {
	if strings.TrimSpace(p.Name) == "" {
		p.Name = "From mouse"
	}
	if strings.TrimSpace(p.ID) == "" {
		p.ID = newID()
	}
	if err := validateProfile(&p); err != nil {
		return Profile{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	name := s.uniqueNameLocked(strings.TrimSpace(p.Name))
	p.ID = newID()
	p.Name = name
	now := time.Now().UTC()
	p.CreatedAt, p.UpdatedAt = now, now
	s.data.Profiles = append(s.data.Profiles, cloneProfile(p))
	return cloneProfile(p), s.writeLocked()
}

func (s *Store) profileLocked(id string) (Profile, bool) {
	for _, p := range s.data.Profiles {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

func (s *Store) nameTakenLocked(name, ignoreID string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, p := range s.data.Profiles {
		if p.ID != ignoreID && strings.ToLower(strings.TrimSpace(p.Name)) == name {
			return true
		}
	}
	return false
}

func (s *Store) uniqueNameLocked(base string) string {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "Profile"
	}
	if !s.nameTakenLocked(base, "") {
		return base
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s (%d)", base, n)
		if !s.nameTakenLocked(candidate, "") {
			return candidate
		}
	}
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("profile-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

func (s *Store) writeLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return fmt.Errorf("store: encode: %w", err)
	}
	raw = append(raw, '\n')
	if err := writeFileAtomic(s.path, raw, 0o600); err != nil {
		return fmt.Errorf("store: save: %w", err)
	}
	return nil
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// Backup writes a timestamped copy of the current store and prunes old
// backups. The reason appears only in the filename.
func (s *Store) Backup(reason string) (BackupInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.backupLocked(reason)
}

func sanitizeReason(reason string) string {
	reason = strings.ToLower(strings.TrimSpace(reason))
	var b strings.Builder
	for _, r := range reason {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
			continue
		}
		if r == ' ' || r == '_' {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "backup"
	}
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

func (s *Store) backupLocked(reason string) (BackupInfo, error) {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return BackupInfo{}, err
	}
	raw = append(raw, '\n')
	now := time.Now().UTC()
	name := fmt.Sprintf("store-%s-%s.json", now.Format("20060102-150405.000000000"), sanitizeReason(reason))
	path := filepath.Join(s.backupDir, name)
	if err := writeFileAtomic(path, raw, 0o600); err != nil {
		return BackupInfo{}, err
	}
	_ = s.pruneBackupsLocked()
	info, _ := os.Stat(path)
	bi := BackupInfo{Name: name, Reason: sanitizeReason(reason), Modified: now}
	if info != nil {
		bi.Size = info.Size()
	}
	return bi, nil
}

func (s *Store) pruneBackupsLocked() error {
	entries, err := os.ReadDir(s.backupDir)
	if err != nil {
		return err
	}
	var files []BackupInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "store-") || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, BackupInfo{Name: e.Name(), Size: info.Size(), Modified: info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Modified.After(files[j].Modified) })
	for i := MaxBackups; i < len(files); i++ {
		_ = os.Remove(filepath.Join(s.backupDir, files[i].Name))
	}
	return nil
}

// Backups lists full-store backups, newest first.
func (s *Store) Backups() ([]BackupInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(s.backupDir)
	if err != nil {
		return nil, err
	}
	out := make([]BackupInfo, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "store-") || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		reason := ""
		if parts := strings.SplitN(strings.TrimSuffix(e.Name(), ".json"), "-", 4); len(parts) == 4 {
			reason = parts[3]
		}
		out = append(out, BackupInfo{Name: e.Name(), Reason: reason, Size: info.Size(), Modified: info.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
	return out, nil
}

// RestoreBackup replaces the store with a validated backup after making a
// safety copy of the current store.
func (s *Store) RestoreBackup(name string) (Data, error) {
	if name != filepath.Base(name) || name == "." || name == ".." {
		return Data{}, errors.New("store: invalid backup name")
	}
	raw, err := os.ReadFile(filepath.Join(s.backupDir, name))
	if err != nil {
		return Data{}, err
	}
	var d Data
	if err := json.Unmarshal(raw, &d); err != nil {
		return Data{}, fmt.Errorf("store: backup is not valid JSON: %w", err)
	}
	if err := validateData(&d); err != nil {
		return Data{}, fmt.Errorf("store: backup: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.backupLocked("pre-restore"); err != nil {
		return Data{}, err
	}
	// The command sequence high-water mark is operational safety state, not
	// profile data. Restoring an old backup must not make the next write reuse
	// a recently acknowledged sequence.
	seq := s.data.Settings.LastSequence
	if seq < 1 || seq > 255 {
		seq = 1
	}
	d.Settings.LastSequence = seq
	s.data = d
	if err := s.writeLocked(); err != nil {
		return Data{}, err
	}
	return cloneData(s.data), nil
}
