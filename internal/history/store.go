package history

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/GoreeCloud/overview/internal/observation"
)

const (
	schema  = 1
	maxFile = 32 << 20
)

// Store keeps one file for each source in a private folder. Each save replaces
// the whole file in one step, so a crash leaves the old or the new version.
type Store struct {
	dir  string
	lock *os.File
}

type envelope struct {
	Schema int             `json:"schema"`
	SHA256 string          `json:"sha256"`
	Record json.RawMessage `json:"record"`
}

type savedRecord struct {
	Source   string        `json:"source"`
	Subject  string        `json:"subject"`
	At       time.Time     `json:"at"`
	Partial  string        `json:"partial,omitempty"`
	Entities []savedEntity `json:"entities"`
	Unseen   []savedEntity `json:"unseen,omitempty"`
	Changes  []savedChange `json:"changes,omitempty"`
}

// The outer Values field takes precedence over the embedded one, so values can
// be read back using the types that the connector declares.
type savedEntity struct {
	observation.Entity
	Values map[string]json.RawMessage `json:"values,omitempty"`
}

type savedChange struct {
	Change
	Before json.RawMessage `json:"before,omitempty"`
	After  json.RawMessage `json:"after,omitempty"`
}

// Open prepares the folder and makes sure no other Overview is using it.
func Open(dir string) (*Store, error) {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("the data folder could not be created: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return nil, errors.New("the data folder must be a folder that only you can open (mode 700)")
	}
	f, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lock(f); err != nil {
		f.Close()
		return nil, err
	}
	// A crash during a save can leave an unfinished file behind.
	unfinished, _ := filepath.Glob(filepath.Join(dir, ".new-*"))
	for _, path := range unfinished {
		if err := os.Remove(path); err != nil {
			f.Close()
			return nil, err
		}
	}
	return &Store{dir: dir, lock: f}, nil
}

func (s *Store) Close() error { return s.lock.Close() }

func (s *Store) path(d observation.Descriptor) string { return filepath.Join(s.dir, d.ID+".json") }

// Load returns the saved record, or an empty one if there is none. It never
// changes or removes a file that it cannot use.
func (s *Store) Load(d observation.Descriptor, now time.Time) (Record, error) {
	refuse := func(why string) (Record, error) {
		return Record{}, fmt.Errorf("saved history %s %s. The file was left as it is", s.path(d), why)
	}
	f, err := os.Open(s.path(d))
	if errors.Is(err, os.ErrNotExist) {
		return Record{}, nil
	}
	if err != nil {
		return Record{}, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return Record{}, err
	}
	var e envelope
	if len(raw) > maxFile || json.Unmarshal(raw, &e) != nil {
		return refuse("is damaged")
	}
	if e.Schema != schema {
		return refuse("was written by a different version of Overview")
	}
	if sum := sha256.Sum256(e.Record); hex.EncodeToString(sum[:]) != e.SHA256 {
		return refuse("is damaged")
	}
	var r savedRecord
	if json.Unmarshal(e.Record, &r) != nil || r.Source != d.ID {
		return refuse("is damaged")
	}
	if r.Subject != d.Subject {
		return refuse(fmt.Sprintf("belongs to %q, not %q. Use a different data folder", r.Subject, d.Subject))
	}
	types := declared(d)
	out := Record{At: r.At, Batch: observation.Batch{Partial: r.Partial}}
	out.Batch.Entities, err = entities(r.Entities, types)
	if err != nil {
		return refuse("is damaged")
	}
	out.Unseen, err = entities(r.Unseen, types)
	if err != nil {
		return refuse("is damaged")
	}
	for _, c := range r.Changes {
		if keep, err := change(&c, types); err != nil {
			return refuse("is damaged")
		} else if keep {
			out.Changes = append(out.Changes, c.Change)
		}
	}
	// Saved data gets the same checks as data from the source.
	if out.At.IsZero() || out.At.After(now.Add(5*time.Minute)) || d.Check(out.Batch, now) != nil || d.Check(observation.Batch{Entities: out.Unseen}, now) != nil {
		return refuse("is damaged, or this computer's clock is wrong")
	}
	out.Changes = trim(out.Changes, now)
	return out, nil
}

func declared(d observation.Descriptor) map[string]map[string]observation.Type {
	out := map[string]map[string]observation.Type{}
	for _, k := range d.Kinds {
		out[k.Name] = map[string]observation.Type{"name": observation.Text, "status": observation.Text}
		for _, m := range k.Metrics {
			out[k.Name][m.Name] = m.Type
		}
	}
	return out
}

// entities drops whatever the connector no longer declares, so an update that
// collects less also keeps less.
func entities(saved []savedEntity, types map[string]map[string]observation.Type) ([]observation.Entity, error) {
	var out []observation.Entity
	for _, s := range saved {
		metrics, known := types[s.Kind]
		if !known {
			continue
		}
		e := s.Entity
		e.Values = map[string]observation.Value{}
		for name, raw := range s.Values {
			t, ok := metrics[name]
			if !ok {
				continue
			}
			v, err := observation.ParseValue(t, raw)
			if err != nil {
				return nil, err
			}
			e.Values[name] = v
		}
		out = append(out, e)
	}
	return out, nil
}

func change(c *savedChange, types map[string]map[string]observation.Type) (bool, error) {
	metrics, known := types[c.Kind]
	if !known {
		return false, nil
	}
	if c.What != Changed {
		return c.What == Added || c.What == Removed, nil
	}
	t, ok := metrics[c.Metric]
	if !ok {
		return false, nil
	}
	for _, side := range []struct {
		raw json.RawMessage
		to  **observation.Value
	}{{c.Before, &c.Change.Before}, {c.After, &c.Change.After}} {
		if side.raw == nil {
			continue
		}
		v, err := observation.ParseValue(t, side.raw)
		if err != nil {
			return false, err
		}
		*side.to = &v
	}
	return true, nil
}

// Save replaces the source's file.
func (s *Store) Save(d observation.Descriptor, r Record) error {
	record, err := json.Marshal(struct {
		Source   string               `json:"source"`
		Subject  string               `json:"subject"`
		At       time.Time            `json:"at"`
		Partial  string               `json:"partial,omitempty"`
		Entities []observation.Entity `json:"entities"`
		Unseen   []observation.Entity `json:"unseen,omitempty"`
		Changes  []Change             `json:"changes,omitempty"`
	}{d.ID, d.Subject, r.At, r.Batch.Partial, r.Batch.Entities, r.Unseen, r.Changes})
	if err != nil {
		return err
	}
	sum := sha256.Sum256(record)
	raw, err := json.Marshal(envelope{schema, hex.EncodeToString(sum[:]), record})
	if err != nil {
		return err
	}
	if len(raw) > maxFile {
		return errors.New("history is too large to save")
	}
	return s.replace(s.path(d), raw)
}

func (s *Store) replace(path string, raw []byte) (err error) {
	f, err := os.CreateTemp(s.dir, ".new-*") // Private to this account.
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	if _, err = io.Copy(f, bytes.NewReader(raw)); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	return s.sync()
}

// Erase removes everything saved about a source.
func (s *Store) Erase(d observation.Descriptor) error {
	if err := os.Remove(s.path(d)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return s.sync()
}

// sync makes a rename or removal survive a power cut.
func (s *Store) sync() error {
	d, err := os.Open(s.dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
