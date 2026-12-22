// Package storage persists bot projects, topic mappings, settings, and history in bbolt.
package storage

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	bbolt "go.etcd.io/bbolt"
)

const (
	bucketProjects      = "projects"
	bucketMapping       = "mapping"        // key: chatID:topicID, value: projectName
	bucketModels        = "models"         // key: projectName, value: model
	bucketRules         = "rules"          // key: projectName, value: custom instruction
	bucketHistoryLimits = "history_limits" // key: projectName, value: limit
	bucketHistory       = "history"        // parent bucket for per-project history
	bucketWebSearch     = "websearch"      // key: projectName, value: search context size or off
	bucketReasoning     = "reasoning"      // key: projectName, value: reasoning effort
	bucketTranscribe    = "transcribe"     // key: projectName, value: on/off

	defaultWebSearch = "off"
	defaultReasoning = "medium"
	defaultTranscribe = "off"
)

var (
	// ErrNotFound reports that a requested record or mapping does not exist in the store.
	ErrNotFound    = errors.New("not found")
	errStoreClosed = errors.New("storage: store is closed")
)

// HistoryMessage represents a stored message in project history.
type HistoryMessage struct {
	Role    string `json:"role"`
	WhoID   int64  `json:"who_id"`
	WhoName string `json:"who_name"`
	When    int64  `json:"when"`
	Content string `json:"content"`
}

// ProjectConfig holds all per-project settings loaded atomically in a single read transaction.
type ProjectConfig struct {
	Model        string
	Instruction  string
	HistoryLimit int
	WebSearch    string
	Reasoning    string
	Transcribe   string
}

// Store encapsulates a bbolt database for bot projects, mappings, settings, and history.
type Store struct {
	mu sync.RWMutex
	db *bbolt.DB
}

// Open opens the bbolt database at path and ensures all required buckets exist.
// It fails fast if path is empty or its parent directory does not exist.
func Open(path string) (*Store, error) {
	cleanPath := strings.TrimSpace(path)
	if cleanPath == "" {
		return nil, errors.New("storage: database path is required")
	}
	db, err := bbolt.Open(cleanPath, 0600, &bbolt.Options{Timeout: 1 * time.Second})
	if err != nil {
		return nil, err
	}
	err = db.Update(func(tx *bbolt.Tx) error {
		for _, name := range []string{
			bucketProjects,
			bucketMapping,
			bucketModels,
			bucketRules,
			bucketHistoryLimits,
			bucketHistory,
			bucketWebSearch,
			bucketReasoning,
			bucketTranscribe,
		} {
			if _, err := tx.CreateBucketIfNotExists([]byte(name)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return &Store{db: db}, nil
}

// Close releases the underlying database. Safe to call on a nil receiver or multiple times.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	db := s.db
	s.db = nil
	s.mu.Unlock()
	if db == nil {
		return nil
	}
	return db.Close()
}

func (s *Store) withView(ctx context.Context, fn func(tx *bbolt.Tx) error) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if s == nil {
		return errStoreClosed
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.db == nil {
		return errStoreClosed
	}
	return s.db.View(fn)
}

func (s *Store) withUpdate(ctx context.Context, fn func(tx *bbolt.Tx) error) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if s == nil {
		return errStoreClosed
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.db == nil {
		return errStoreClosed
	}
	return s.db.Update(fn)
}

// SaveProject registers a project name without any associated API key.
func (s *Store) SaveProject(ctx context.Context, name string) error {
	return s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketProjects))
		return b.Put([]byte(name), []byte{})
	})
}

// ProjectExists checks if a project is present in the database.
func (s *Store) ProjectExists(ctx context.Context, name string) (bool, error) {
	var exists bool
	err := s.withView(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketProjects))
		if b.Get([]byte(name)) != nil {
			exists = true
		}
		return nil
	})
	return exists, err
}

// SaveProjectModel stores the selected model for the given project.
func (s *Store) SaveProjectModel(ctx context.Context, name, model string) error {
	return s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketModels))
		return b.Put([]byte(name), []byte(model))
	})
}

// LoadProjectModel returns the stored model for the project, or ErrNotFound if unset.
func (s *Store) LoadProjectModel(ctx context.Context, name string) (string, error) {
	var val []byte
	err := s.withView(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketModels))
		v := b.Get([]byte(name))
		if v == nil {
			return fmt.Errorf("model for project %q: %w", name, ErrNotFound)
		}
		val = append([]byte(nil), v...)
		return nil
	})
	return string(val), err
}

// SaveProjectWebSearch stores the web search setting for a project.
func (s *Store) SaveProjectWebSearch(ctx context.Context, name, setting string) error {
	return s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketWebSearch))
		return b.Put([]byte(name), []byte(setting))
	})
}

// LoadProjectWebSearch returns the web search setting for a project. Default is "off".
func (s *Store) LoadProjectWebSearch(ctx context.Context, name string) (string, error) {
	var val []byte
	err := s.withView(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketWebSearch))
		if v := b.Get([]byte(name)); v != nil {
			val = append([]byte(nil), v...)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(val) == 0 {
		return defaultWebSearch, nil
	}
	return string(val), nil
}

// SaveProjectReasoning stores the reasoning effort for a project.
func (s *Store) SaveProjectReasoning(ctx context.Context, name, effort string) error {
	return s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketReasoning))
		return b.Put([]byte(name), []byte(effort))
	})
}

// LoadProjectReasoning returns the reasoning effort for a project. Default is "medium".
func (s *Store) LoadProjectReasoning(ctx context.Context, name string) (string, error) {
	var val []byte
	err := s.withView(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketReasoning))
		if v := b.Get([]byte(name)); v != nil {
			val = append([]byte(nil), v...)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(val) == 0 {
		return defaultReasoning, nil
	}
	return string(val), nil
}

// SaveProjectTranscribe stores the audio transcription setting for a project.
func (s *Store) SaveProjectTranscribe(ctx context.Context, name, setting string) error {
	return s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketTranscribe))
		return b.Put([]byte(name), []byte(setting))
	})
}

// LoadProjectTranscribe returns the audio transcription setting for a project. Default is "off".
func (s *Store) LoadProjectTranscribe(ctx context.Context, name string) (string, error) {
	var val []byte
	err := s.withView(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketTranscribe))
		if v := b.Get([]byte(name)); v != nil {
			val = append([]byte(nil), v...)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(val) == 0 {
		return defaultTranscribe, nil
	}
	return string(val), nil
}

// SaveProjectInstruction stores the custom instruction for the project.
func (s *Store) SaveProjectInstruction(ctx context.Context, name, instr string) error {
	return s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketRules))
		return b.Put([]byte(name), []byte(instr))
	})
}

// LoadProjectInstruction returns the stored instruction for the project, or ErrNotFound if unset.
func (s *Store) LoadProjectInstruction(ctx context.Context, name string) (string, error) {
	var val []byte
	err := s.withView(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketRules))
		v := b.Get([]byte(name))
		if v == nil {
			return fmt.Errorf("instruction for project %q: %w", name, ErrNotFound)
		}
		val = append([]byte(nil), v...)
		return nil
	})
	return string(val), err
}

// LoadProjectConfig reads all settings for a project in a single atomic bbolt View transaction.
// Missing keys receive the same defaults as the individual LoadProject* methods.
func (s *Store) LoadProjectConfig(ctx context.Context, project string) (ProjectConfig, error) {
	cfg := ProjectConfig{
		WebSearch:  defaultWebSearch,
		Reasoning:  defaultReasoning,
		Transcribe: defaultTranscribe,
	}
	key := []byte(project)
	err := s.withView(ctx, func(tx *bbolt.Tx) error {
		if v := tx.Bucket([]byte(bucketModels)).Get(key); len(v) > 0 {
			cfg.Model = string(v)
		}
		if v := tx.Bucket([]byte(bucketRules)).Get(key); len(v) > 0 {
			cfg.Instruction = string(v)
		}
		if v := tx.Bucket([]byte(bucketHistoryLimits)).Get(key); v != nil {
			limit, err := strconv.Atoi(string(v))
			if err != nil {
				return fmt.Errorf("parse history limit for project %q: %w", project, err)
			}
			cfg.HistoryLimit = limit
		}
		if v := tx.Bucket([]byte(bucketWebSearch)).Get(key); len(v) > 0 {
			cfg.WebSearch = string(v)
		}
		if v := tx.Bucket([]byte(bucketReasoning)).Get(key); len(v) > 0 {
			cfg.Reasoning = string(v)
		}
		if v := tx.Bucket([]byte(bucketTranscribe)).Get(key); len(v) > 0 {
			cfg.Transcribe = string(v)
		}
		return nil
	})
	if err != nil {
		return ProjectConfig{}, err
	}
	return cfg, nil
}

// MapTopic links a chat topic to a project.
func (s *Store) MapTopic(ctx context.Context, chatID int64, topicID int, project string) error {
	key := fmt.Sprintf("%d:%d", chatID, topicID)
	return s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketMapping))
		return b.Put([]byte(key), []byte(project))
	})
}

// UnmapTopic removes the association between a chat topic and a project.
func (s *Store) UnmapTopic(ctx context.Context, chatID int64, topicID int) error {
	key := fmt.Sprintf("%d:%d", chatID, topicID)
	return s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketMapping))
		return b.Delete([]byte(key))
	})
}

// GetMappedProject returns the project associated with the chat topic, or ErrNotFound if unmapped.
func (s *Store) GetMappedProject(ctx context.Context, chatID int64, topicID int) (string, error) {
	var proj []byte
	key := fmt.Sprintf("%d:%d", chatID, topicID)
	err := s.withView(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketMapping))
		v := b.Get([]byte(key))
		if v == nil {
			return fmt.Errorf("mapping %d:%d: %w", chatID, topicID, ErrNotFound)
		}
		proj = append([]byte(nil), v...)
		return nil
	})
	return string(proj), err
}

// ListProjects returns all stored project names.
func (s *Store) ListProjects(ctx context.Context) ([]string, error) {
	var names []string
	err := s.withView(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketProjects))
		return b.ForEach(func(k, _ []byte) error {
			names = append(names, string(k))
			return nil
		})
	})
	return names, err
}

// SaveHistoryLimit sets the history limit for a project.
func (s *Store) SaveHistoryLimit(ctx context.Context, project string, limit int) error {
	return s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketHistoryLimits))
		return b.Put([]byte(project), []byte(strconv.Itoa(limit)))
	})
}

// LoadHistoryLimit retrieves the history limit for a project. Default is 0.
func (s *Store) LoadHistoryLimit(ctx context.Context, project string) (int, error) {
	var limit int
	err := s.withView(ctx, func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte(bucketHistoryLimits))
		v := b.Get([]byte(project))
		if v == nil {
			limit = 0
			return nil
		}
		i, err := strconv.Atoi(string(v))
		if err != nil {
			return err
		}
		limit = i
		return nil
	})
	return limit, err
}

// AddHistoryMessage stores a message for the given project.
func (s *Store) AddHistoryMessage(ctx context.Context, project string, msg HistoryMessage) error {
	return s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		hb := tx.Bucket([]byte(bucketHistory))
		pb, err := hb.CreateBucketIfNotExists([]byte(project))
		if err != nil {
			return err
		}
		id, err := pb.NextSequence()
		if err != nil {
			return err
		}
		key := make([]byte, 8)
		binary.BigEndian.PutUint64(key, id)
		data, err := json.Marshal(msg)
		if err != nil {
			return err
		}
		return pb.Put(key, data)
	})
}

// LoadProjectHistory returns all stored history messages for a project.
func (s *Store) LoadProjectHistory(ctx context.Context, project string) ([]HistoryMessage, error) {
	var items []HistoryMessage
	err := s.withView(ctx, func(tx *bbolt.Tx) error {
		hb := tx.Bucket([]byte(bucketHistory))
		pb := hb.Bucket([]byte(project))
		if pb == nil {
			return nil
		}
		return pb.ForEach(func(_, v []byte) error {
			var m HistoryMessage
			if err := json.Unmarshal(v, &m); err != nil {
				return err
			}
			items = append(items, m)
			return nil
		})
	})
	return items, err
}

// CountProjectHistory returns the number of stored messages for a project.
func (s *Store) CountProjectHistory(ctx context.Context, project string) (int, error) {
	var count int
	err := s.withView(ctx, func(tx *bbolt.Tx) error {
		hb := tx.Bucket([]byte(bucketHistory))
		pb := hb.Bucket([]byte(project))
		if pb == nil {
			count = 0
			return nil
		}
		count = pb.Stats().KeyN
		return nil
	})
	return count, err
}

// TrimProjectHistory ensures the stored messages do not exceed the limit.
func (s *Store) TrimProjectHistory(ctx context.Context, project string, limit int) error {
	if limit <= 0 {
		return nil
	}
	return s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		hb := tx.Bucket([]byte(bucketHistory))
		pb := hb.Bucket([]byte(project))
		if pb == nil {
			return nil
		}
		excess := pb.Stats().KeyN - limit
		if excess <= 0 {
			return nil
		}
		c := pb.Cursor()
		for i := 0; i < excess; i++ {
			k, _ := c.First()
			if k == nil {
				break
			}
			if err := c.Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

// ClearProjectHistory deletes all stored messages for a project and returns the number removed.
func (s *Store) ClearProjectHistory(ctx context.Context, project string) (int, error) {
	var count int
	err := s.withUpdate(ctx, func(tx *bbolt.Tx) error {
		hb := tx.Bucket([]byte(bucketHistory))
		pb := hb.Bucket([]byte(project))
		if pb == nil {
			return nil
		}
		count = pb.Stats().KeyN
		return hb.DeleteBucket([]byte(project))
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}
