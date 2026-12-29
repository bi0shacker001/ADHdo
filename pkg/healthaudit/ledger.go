// Vikunja is a to-do list application to facilitate your life.
// Copyright 2018-present Vikunja and contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

// Package healthaudit provides ADHdo's independent sensitive-access ledger.
// It does not change or depend on the upstream licensed audit product.
package healthaudit

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Event struct {
	Time           time.Time              `json:"time"`
	RequestID      string                 `json:"request_id"`
	Stage          string                 `json:"stage"`
	Method         string                 `json:"method"`
	Route          string                 `json:"route"`
	ActorID        int64                  `json:"actor_id,omitempty"`
	AuthKind       string                 `json:"auth_kind,omitempty"`
	CredentialID   int64                  `json:"credential_id,omitempty"`
	ObjectIDs      map[string]int64       `json:"object_ids,omitempty"`
	Status         int                    `json:"status,omitempty"`
	TaskCollection *TaskCollectionResult  `json:"task_collection,omitempty"`
	TaskCreate     *TaskCreateDecision    `json:"task_create,omitempty"`
	TaskChange     *TaskChangeDecision    `json:"task_change,omitempty"`
	ProjectCreate  *ProjectCreateDecision `json:"project_create,omitempty"`
	ProjectChange  *ProjectChangeDecision `json:"project_change,omitempty"`
	UserSettings   *UserSettingsDecision  `json:"user_settings,omitempty"`
}

type Ledger struct {
	path   string
	mu     sync.Mutex
	failed bool
}

// Require an operator-provisioned, private, regular local file. Rotation and
// retention are the operator's responsibility; this writer never deletes history.
func Open(path string) (*Ledger, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("health audit path must be absolute")
	}
	l := &Ledger{path: path}
	f, err := l.openFile()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err = f.Sync(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *Ledger) openFile() (*os.File, error) {
	info, err := os.Lstat(l.path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("health audit file must be existing, regular and private")
	}
	f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) || !actual.Mode().IsRegular() || actual.Mode().Perm()&0077 != 0 {
		f.Close()
		return nil, errors.New("health audit file changed during open")
	}
	return f, nil
}

// Healthy checks sink identity and latches a prior write failure until a
// successful append proves recovery.
func (l *Ledger) Healthy() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := l.openFile()
	if err != nil {
		l.failed = true
		return false
	}
	defer f.Close()
	if f.Sync() != nil {
		l.failed = true
	}
	return !l.failed
}

func (l *Ledger) Append(event Event) (err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	defer func() { l.failed = err != nil }()
	event.Time = time.Now().UTC()
	line, err := json.Marshal(event)
	if err != nil {
		return err
	}
	f, err := l.openFile()
	if err != nil {
		return err
	}
	defer f.Close()
	line = append(line, '\n')
	n, err := f.Write(line)
	if err != nil {
		return err
	}
	if n != len(line) {
		return io.ErrShortWrite
	}
	if err = f.Sync(); err != nil {
		return err
	}
	return f.Close()
}
