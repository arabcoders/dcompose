package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/arabcoders/dcompose/internal/engine"
)

func getUpdates(t *testing.T, a *agent) []updateRecord {
	t.Helper()
	w := request(a, "GET", "/updates", "")
	var response updateHistory
	if 200 != w.Code || nil != json.Unmarshal(w.Body.Bytes(), &response) || nil == response.Updates || 0 != response.Version {
		t.Fatalf("updates: %d %s", w.Code, w.Body)
	}
	return response.Updates
}

func TestUpdateHistory(t *testing.T) {
	a, fake := executionFixture(t)
	const automatic = `{"action":"update","service":"web","automatic":true}`
	write(t, filepath.Join(fake, "ps"), `[{"ID":"one","Name":"web-1","Service":"web","State":"running","Image":"example:latest"}]`)
	for _, action := range []string{`{"action":"pull"}`, `{"action":"deploy"}`} {
		completed(t, a, request(a, "POST", "/stacks/demo/actions", action))
	}
	requestAutomaticUpdate(a, "missing")
	write(t, filepath.Join(fake, "local-image-example"), "sha256:old")
	for _, action := range []string{automatic, `{"action":"update","service":"web"}`, `{"action":"update"}`} {
		completed(t, a, request(a, "POST", "/stacks/demo/actions", action))
	}
	if updates := getUpdates(t, a); 0 != len(updates) {
		t.Fatalf("non-update, rejected or unchanged updates recorded: %+v", updates)
	}
	write(t, filepath.Join(fake, "local-image-example"), "sha256:new")
	completed(t, a, request(a, "POST", "/stacks/demo/actions", automatic))
	updates := getUpdates(t, a)
	if 1 != len(updates) || "automatic" != updates[0].Source || "success" != updates[0].Result || "demo" != updates[0].Stack ||
		"web" != updates[0].Service || "example:latest" != updates[0].Image || "sha256:old" != updates[0].PreviousImageID ||
		"sha256:new" != updates[0].NewImageID ||
		updates[0].UpdatedAt.IsZero() ||
		"" != updates[0].Error {
		t.Fatalf("successful update: %+v", updates)
	}
	write(t, filepath.Join(fake, "fail"), "")
	completed(t, a, request(a, "POST", "/stacks/demo/actions", automatic))
	restarted := newAgent(a.ctx, a.config)
	restored := getUpdates(t, restarted)
	if 2 != len(restored) || restored[1] != updates[0] || "failed" != restored[0].Result || "" == restored[0].Error ||
		strings.Contains(restored[0].Error, "docker failed") {
		t.Fatalf("restored history: %+v", restored)
	}
}

func TestUpdateLimit(t *testing.T) {
	a, _ := fixture(t)
	history := updateHistory{Version: 1}
	for i := 500; 0 < i; i-- {
		history.Updates = append(history.Updates, updateRecord{UpdatedAt: time.Unix(int64(i), 0).UTC(), Result: "success"})
	}
	data, err := json.Marshal(history)
	if nil != err {
		t.Fatal(err)
	}
	path := filepath.Join(filepath.Dir(a.config.path), "state", "updates.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); nil != err {
		t.Fatal(err)
	}
	write(t, path, string(data))
	a.recordUpdates([]updateRecord{{Source: "manual", UpdatedAt: time.Unix(250, 1).UTC(), Result: "failed"}})
	updates := getUpdates(t, a)
	if 500 != len(updates) || "automatic" != updates[0].Source || "failed" != updates[250].Result || 2 != updates[499].UpdatedAt.Unix() {
		t.Fatal("history did not keep the latest 500 updates in descending order")
	}
}

func TestManualUpdate(t *testing.T) {
	a, _ := executionFixture(t)
	completed(t, a, request(a, "POST", "/stacks/demo/actions", `{"action":"update","service":"web"}`))
	updates := getUpdates(t, a)
	if 1 != len(updates) || "manual" != updates[0].Source || "web" != updates[0].Service || "success" != updates[0].Result ||
		"sha256:old" != updates[0].PreviousImageID ||
		"sha256:new" != updates[0].NewImageID {
		t.Fatalf("manual update: %+v", updates)
	}
}

func TestStackUpdateHistory(t *testing.T) {
	for _, failure := range []string{"success", "fail-up"} {
		t.Run(failure, func(t *testing.T) {
			a, fake := executionFixture(t)
			write(t, filepath.Join(fake, "ps"), `[
				{"Name":"a","Service":"web","State":"running","Image":"example:latest"},
				{"Name":"b","Service":"web","State":"running"},
				{"Name":"c","Service":"invalid","State":"running"},
				{"Name":"d","Service":"current","State":"running"},
				{"Name":"e","Service":"worker","State":"running"}]`)
			write(t, filepath.Join(fake, "container-image-c"), `{}`)
			write(t, filepath.Join(fake, "container-image-d"), `{"id":"sha256:new","ref":"example"}`)
			if "fail-up" == failure {
				write(t, filepath.Join(fake, failure), "")
			}
			completed(t, a, request(a, "POST", "/stacks/demo/actions", `{"action":"update"}`))
			updates := getUpdates(t, a)
			if "fail-up" == failure {
				if 1 != len(updates) || "failed" != updates[0].Result || "manual" != updates[0].Source || "" != updates[0].Service ||
					"" == updates[0].Error ||
					strings.Contains(updates[0].Error, "docker failed") {
					t.Fatalf("stack failure: %+v", updates)
				}
				return
			}
			seen := map[string]bool{}
			for _, u := range updates {
				if "manual" != u.Source || "success" != u.Result || "sha256:old" != u.PreviousImageID || "sha256:new" != u.NewImageID {
					t.Fatalf("stack update: %+v", u)
				}
				seen[u.Service] = true
			}
			if 2 != len(updates) || !seen["web"] || !seen["worker"] {
				t.Fatalf("changed services: %+v", updates)
			}
		})
	}
}

func TestUpdateRecovery(t *testing.T) {
	a, fake := executionFixture(t)
	driver := &detachedDriver{Driver: a.engine, self: &engine.SelfContainer{Project: "demo"}}
	driver.state = func(context.Context, string) (engine.DetachedState, error) { return engine.DetachedState{}, nil }
	a.engine = driver
	a.initDetached(fake)
	dir, err := a.stackPath("demo", false)
	if nil != err {
		t.Fatal(err)
	}
	base, err := a.engineStack("demo", dir)
	if nil != err {
		t.Fatal(err)
	}
	write(
		t,
		filepath.Join(fake, "ps"),
		`[{"Name":"a","Service":"web","State":"running"},{"Name":"b","Service":"worker","State":"running"}]`,
	)
	op := &operation{ID: "0123456789abcdef", Stack: "demo", Action: "update"}
	if err := a.prepareDetached(op, base, ""); nil != err {
		t.Fatal(err)
	}
	path := filepath.Join(a.operationsDir, op.ID)
	if err := RunOperation(a.ctx, filepath.Join(path, "request.json")); nil != err {
		t.Fatal(err)
	}
	result, err := readDetachedResult(filepath.Join(path, "result.json"), op)
	if nil != err || 2 != len(result.Updates) || "manual" != result.Updates[0].Source || result.Updates[0].UpdatedAt.IsZero() {
		t.Fatalf("helper update: %+v %v", result.Updates, err)
	}
	for range 2 {
		restarted := newAgent(a.ctx, a.config)
		restarted.engine = driver
		restarted.initDetached(fake)
		restarted.work.Wait()
		updates := getUpdates(t, restarted)
		if 2 != len(updates) || !slices.Contains(updates, result.Updates[0]) ||
			!slices.Contains(updates, result.Updates[1]) {
			t.Fatalf("recovered updates: %+v", updates)
		}
	}
}
