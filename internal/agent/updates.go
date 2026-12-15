package agent

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/arabcoders/dcompose/internal/configutil"
)

type updateRecord struct {
	Source          string    `json:"source"`
	Stack           string    `json:"stack"`
	Service         string    `json:"service"`
	Image           string    `json:"image"`
	PreviousImageID string    `json:"previous_image_id,omitempty"`
	NewImageID      string    `json:"new_image_id,omitempty"`
	UpdatedAt       time.Time `json:"updated_at"`
	Result          string    `json:"result"`
	Error           string    `json:"error,omitempty"`
}

type updateHistory struct {
	Version int            `json:"version"`
	Updates []updateRecord `json:"updates"`
}

type updateAttempt struct {
	updateRecord
	changed []updateRecord
}

func newUpdate(automatic bool, action, stack, service string) *updateAttempt {
	if "update" != action {
		return nil
	}
	source := "manual"
	if automatic {
		source = "automatic"
	}
	return &updateAttempt{Source: source, Stack: stack, Service: service}
}

func (u *updateAttempt) complete(code int) []updateRecord {
	if nil == u {
		return nil
	}
	now := time.Now().UTC()
	if 0 != code {
		u.UpdatedAt = now
		u.Result = "failed"
		// Compose output and engine errors can contain registry credentials.
		u.Error = fmt.Sprintf("%s failed (exit code %d)", u.Error, code)
		return []updateRecord{u.updateRecord}
	}
	for i := range u.changed {
		u.changed[i].UpdatedAt = now
		u.changed[i].Result = "success"
	}
	return u.changed
}

func defaultUpdateSource(updates []updateRecord) {
	for i := range updates {
		if "" == updates[i].Source {
			updates[i].Source = "automatic"
		}
	}
}

func (a *agent) updatesPath() string {
	return filepath.Join(filepath.Dir(a.config.path), "state", "updates.json")
}

func (a *agent) readUpdates() (updateHistory, error) {
	var history updateHistory
	data, err := os.ReadFile(a.updatesPath())
	if os.IsNotExist(err) {
		return updateHistory{Version: 1, Updates: []updateRecord{}}, nil
	}
	if nil != err {
		return history, err
	}
	if err := json.Unmarshal(data, &history); nil != err {
		return history, err
	}
	if 1 != history.Version || nil == history.Updates {
		return history, fmt.Errorf("invalid update history or unsupported version %d", history.Version)
	}
	defaultUpdateSource(history.Updates)
	return history, nil
}

func (a *agent) listUpdates(w http.ResponseWriter, _ *http.Request) error {
	history, err := a.readUpdates()
	if nil != err {
		return err
	}
	respond(w, http.StatusOK, struct {
		Updates []updateRecord `json:"updates"`
	}{history.Updates})
	return nil
}

func (a *agent) recordUpdates(updates []updateRecord) {
	if 0 == len(updates) {
		return
	}
	if err := a.saveUpdates(updates); nil != err {
		slog.Error(fmt.Sprintf("Could not save update history for stack %q on node %q to %q: %v",
			updates[0].Stack, a.config.Global.NodeID, a.updatesPath(), err))
	}
}

func (a *agent) saveUpdates(updates []updateRecord) error {
	a.updatesMu.Lock()
	defer a.updatesMu.Unlock()
	history, err := a.readUpdates()
	if nil != err {
		return err
	}
	// Uncollected relay results can be restored more than once.
	count := len(history.Updates)
	for _, update := range updates {
		if !slices.Contains(history.Updates, update) {
			history.Updates = append(history.Updates, update)
		}
	}
	if count == len(history.Updates) {
		return nil
	}
	slices.SortFunc(history.Updates, func(a, b updateRecord) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	if 500 < len(history.Updates) {
		history.Updates = history.Updates[:500]
	}
	data, err := json.Marshal(history)
	if nil != err {
		return err
	}
	return configutil.Write(a.updatesPath(), data)
}
