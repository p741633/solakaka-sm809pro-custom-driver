package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const JournalSchemaVersion = 1

// Outcomes recorded by this application. "acknowledged" means the firmware
// returned the documented command acknowledgement; it is not a flash
// persistence test. "read-back" means the data came from the IAP flash read.
const (
	OutcomeAcknowledged = "firmware-acknowledged"
	OutcomeReadBack     = "read-from-mouse"
	OutcomeMock         = "mock-transfer-simulated"
)

// GroupRecord is the app-side record of one protocol command group. It is not
// a device read-back unless Source is OutcomeReadBack.
type GroupRecord struct {
	Signature  string    `json:"signature"`
	RecordedAt time.Time `json:"recordedAt"`
	Source     string    `json:"source"`
}

// WriteRecord is the latest per-device record. Groups is keyed by the protocol
// group name. Groups that were not rewritten keep their older record.
type WriteRecord struct {
	DeviceID    string                 `json:"deviceId"`
	ProfileID   string                 `json:"profileId,omitempty"`
	ProfileName string                 `json:"profileName,omitempty"`
	Groups      map[string]GroupRecord `json:"groups"`
	Outcome     string                 `json:"outcome,omitempty"`
	RecordedAt  time.Time              `json:"recordedAt"`
}

type journalData struct {
	SchemaVersion int           `json:"schemaVersion"`
	Records       []WriteRecord `json:"records"`
}

// Journal is a concurrency-safe app-side record of acknowledged writes and
// explicit read-backs. It is not hardware state.
type Journal struct {
	mu   sync.RWMutex
	path string
	data journalData
}

// OpenJournal loads or creates the journal.
func OpenJournal(path string) (*Journal, error) {
	if path == "" {
		return nil, errors.New("store: journal path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	j := &Journal{path: path, data: journalData{SchemaVersion: JournalSchemaVersion}}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &j.data); err != nil {
			return nil, fmt.Errorf("store: journal is not valid JSON: %w", err)
		}
		if j.data.SchemaVersion != JournalSchemaVersion {
			return nil, fmt.Errorf("store: unsupported journal schema version %d", j.data.SchemaVersion)
		}
		for i := range j.data.Records {
			if j.data.Records[i].Groups == nil {
				j.data.Records[i].Groups = map[string]GroupRecord{}
			}
		}
	case os.IsNotExist(err):
		// Created on the first recorded transfer.
	default:
		return nil, err
	}
	return j, nil
}

// Merge updates the selected groups for one device. It never deletes records
// for groups not passed in, because those groups were not rewritten.
func (j *Journal) Merge(deviceID, profileID, profileName, source string, groups map[string]string) error {
	if deviceID == "" {
		return errors.New("store: incomplete write record (device is empty)")
	}
	now := time.Now().UTC()
	j.mu.Lock()
	defer j.mu.Unlock()
	idx := -1
	for i := range j.data.Records {
		if j.data.Records[i].DeviceID == deviceID {
			idx = i
			break
		}
	}
	if idx < 0 {
		j.data.Records = append(j.data.Records, WriteRecord{DeviceID: deviceID, Groups: map[string]GroupRecord{}})
		idx = len(j.data.Records) - 1
	}
	rec := &j.data.Records[idx]
	if rec.Groups == nil {
		rec.Groups = map[string]GroupRecord{}
	}
	for k, sig := range groups {
		if k == "" || sig == "" {
			return errors.New("store: empty command group signature")
		}
		rec.Groups[k] = GroupRecord{Signature: sig, RecordedAt: now, Source: source}
	}
	rec.ProfileID = profileID
	rec.ProfileName = profileName
	rec.Outcome = source
	rec.RecordedAt = now
	return j.saveLocked()
}

// Lookup returns the latest record for a device. The maps/slices are copied.
func (j *Journal) Lookup(deviceID string) (WriteRecord, bool) {
	j.mu.RLock()
	defer j.mu.RUnlock()
	for _, r := range j.data.Records {
		if r.DeviceID == deviceID {
			out := r
			out.Groups = make(map[string]GroupRecord, len(r.Groups))
			for k, v := range r.Groups {
				out.Groups[k] = v
			}
			return out, true
		}
	}
	return WriteRecord{}, false
}

// Clear removes the app-side record for one device. It is used after a
// factory reset, when every previously acknowledged group may no longer
// describe the mouse. It does not touch local profiles.
func (j *Journal) Clear(deviceID string) error {
	if deviceID == "" {
		return errors.New("store: incomplete write record (device is empty)")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	for i := range j.data.Records {
		if j.data.Records[i].DeviceID == deviceID {
			j.data.Records = append(j.data.Records[:i], j.data.Records[i+1:]...)
			return j.saveLocked()
		}
	}
	return nil
}

// Records returns all records, newest first.
func (j *Journal) Records() []WriteRecord {
	j.mu.RLock()
	defer j.mu.RUnlock()
	out := make([]WriteRecord, 0, len(j.data.Records))
	for _, r := range j.data.Records {
		rec := r
		rec.Groups = make(map[string]GroupRecord, len(r.Groups))
		for k, v := range r.Groups {
			rec.Groups[k] = v
		}
		out = append(out, rec)
	}
	// Newest first.
	for i := 1; i < len(out); i++ {
		for k := i; k > 0 && out[k].RecordedAt.After(out[k-1].RecordedAt); k-- {
			out[k], out[k-1] = out[k-1], out[k]
		}
	}
	return out
}

// Backup copies the journal into the backup directory.
func (j *Journal) Backup(dir, reason string) (string, error) {
	j.mu.RLock()
	raw, err := json.MarshalIndent(j.data, "", "  ")
	j.mu.RUnlock()
	if err != nil {
		return "", err
	}
	raw = append(raw, '\n')
	name := fmt.Sprintf("last-written-%s-%s.json", time.Now().UTC().Format("20060102-150405.000000000"), sanitizeReason(reason))
	if err := writeFileAtomic(filepath.Join(dir, name), raw, 0o600); err != nil {
		return "", err
	}
	return name, nil
}

func (j *Journal) saveLocked() error {
	raw, err := json.MarshalIndent(j.data, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeFileAtomic(j.path, raw, 0o600)
}
