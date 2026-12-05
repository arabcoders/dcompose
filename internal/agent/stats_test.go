package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/arabcoders/dcompose/internal/engine"
	"github.com/arabcoders/dcompose/internal/protocol"
)

type statsEngine struct {
	engine.Driver
	stats func(context.Context, engine.Stack) ([]engine.ContainerStats, error)
}

func (e *statsEngine) Stats(ctx context.Context, stack engine.Stack) ([]engine.ContainerStats, error) {
	return e.stats(ctx, stack)
}

func statsPayload(t *testing.T, e streamEvent) []engine.ContainerStats {
	t.Helper()
	var payload struct {
		Containers []engine.ContainerStats `json:"containers"`
	}
	if "stack.stats" != e.name || nil != json.Unmarshal(e.data, &payload) {
		t.Fatalf("stats event: %+v", e)
	}
	return payload.Containers
}

func TestStatsSamples(t *testing.T) {
	samples := []engine.ContainerStats{
		{
			ID:            "old-id",
			Name:          "demo-web-1",
			CPU:           "1%",
			Memory:        "1MiB / 8MiB",
			MemoryPercent: "12.5%",
			NetworkIO:     "1kB / 2kB",
			BlockIO:       "3kB / 4kB",
			PIDs:          "5",
		},
		{ID: "new-id", Name: "demo-web-1", CPU: "2%"},
	}
	logs := captureAutomaticLogs(t)
	synctest.Test(t, func(t *testing.T) {
		a, _ := fixture(t)
		dir := seed(t, a, "demo", "compose.yaml")
		var calls atomic.Int32
		a.engine = &statsEngine{stats: func(ctx context.Context, stack engine.Stack) ([]engine.ContainerStats, error) {
			deadline, bounded := ctx.Deadline()
			if !bounded || 0 >= time.Until(deadline) || 10*time.Second < time.Until(deadline) {
				t.Fatal("unbounded sample")
			}
			if "demo" != stack.Name || dir != stack.Dir || filepath.Join(dir, "compose.yaml") != stack.ComposeFile {
				t.Fatalf("sample stack: %+v", stack)
			}
			switch calls.Add(1) {
			case 1:
				return []engine.ContainerStats{samples[0]}, nil
			case 2:
				return nil, engine.ErrStatsContainerGone
			default:
				return []engine.ContainerStats{samples[1]}, nil
			}
		}}
		sampler, sub := a.subscribeStats("demo")
		defer a.unsubscribeStats("demo", sampler, sub)
		received := []engine.ContainerStats{}
		for 2 > len(received) {
			received = append(received, statsPayload(t, <-sub.events)...)
		}
		if 3 != calls.Load() || !reflect.DeepEqual(samples, received) {
			t.Fatalf("fresh stats samples: %+v, %d calls", received, calls.Load())
		}
		if records := operationLogs(t, logs); 0 != len(records) {
			t.Fatalf("skipped stats sample logged: %+v", records)
		}
	})
}

func TestStatsEmpty(t *testing.T) {
	a, _ := fixture(t)
	seed(t, a, "demo", "compose.yaml")
	a.engine = &statsEngine{stats: func(context.Context, engine.Stack) ([]engine.ContainerStats, error) {
		return nil, nil
	}}
	sampler, sub := a.subscribeStats("demo")
	defer a.unsubscribeStats("demo", sampler, sub)
	containers := statsPayload(t, <-sub.events)
	if nil == containers || 0 != len(containers) {
		t.Fatalf("empty stats payload: %+v", containers)
	}
}

func TestStatsShared(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := fixture(t)
		seed(t, a, "demo", "compose.yaml")
		var calls atomic.Int32
		a.engine = &statsEngine{stats: func(context.Context, engine.Stack) ([]engine.ContainerStats, error) {
			calls.Add(1)
			return []engine.ContainerStats{{ID: "one", Name: "demo-web-1", CPU: "1%"}}, nil
		}}
		sampler, first := a.subscribeStats("demo")
		shared, second := a.subscribeStats("demo")
		if sampler != shared {
			t.Fatal("stats attach did not share the sampler")
		}
		statsPayload(t, <-first.events)
		statsPayload(t, <-second.events)
		// One shared sample per interval feeds both subscribers.
		before := calls.Load()
		statsPayload(t, <-first.events)
		statsPayload(t, <-second.events)
		if before+1 != calls.Load() {
			t.Fatalf("shared samples: %d grew to %d", before, calls.Load())
		}
		a.unsubscribeStats("demo", sampler, first)
		before = calls.Load()
		statsPayload(t, <-second.events)
		if before+1 != calls.Load() {
			t.Fatalf("remaining samples: %d grew to %d", before, calls.Load())
		}
		a.mu.Lock()
		_, running := a.samplers["demo"]
		a.mu.Unlock()
		if !running {
			t.Fatal("sampler stopped while a subscriber remained")
		}
		a.unsubscribeStats("demo", sampler, second)
		a.mu.Lock()
		_, stopped := a.samplers["demo"]
		a.mu.Unlock()
		if stopped {
			t.Fatal("sampler outlived its last subscriber")
		}
		before = calls.Load()
		fresh, third := a.subscribeStats("demo")
		if fresh == sampler {
			t.Fatal("terminated sampler was reused")
		}
		defer a.unsubscribeStats("demo", fresh, third)
		statsPayload(t, <-third.events)
		if before+1 != calls.Load() {
			t.Fatalf("resumed samples: %d grew to %d", before, calls.Load())
		}
	})
}

func TestStatsDetachCancels(t *testing.T) {
	a, _ := fixture(t)
	seed(t, a, "demo", "compose.yaml")
	started := make(chan struct{})
	stopped := make(chan error, 1)
	a.engine = &statsEngine{stats: func(ctx context.Context, _ engine.Stack) ([]engine.ContainerStats, error) {
		started <- struct{}{}
		<-ctx.Done()
		stopped <- ctx.Err()
		return nil, ctx.Err()
	}}
	sampler, sub := a.subscribeStats("demo")
	<-started
	a.unsubscribeStats("demo", sampler, sub)
	select {
	case err := <-stopped:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("sample stop: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight sample was not canceled")
	}
}

func statsCommands(t *testing.T, a *agent) (chan<- protocol.ChannelMessage, <-chan protocol.ChannelMessage, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	commands := make(chan protocol.ChannelMessage, 8)
	outgoing := make(chan protocol.ChannelMessage, 8)
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.channelCommands(ctx, "stats-test", commands, outgoing, cancel)
	}()
	stop := func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("stats channel did not stop")
		}
	}
	t.Cleanup(stop)
	return commands, outgoing, stop
}

func TestChannelStatsCancel(t *testing.T) {
	for _, action := range []string{"detach", "disconnect", "replace"} {
		t.Run(action, func(t *testing.T) {
			a, _ := fixture(t)
			seed(t, a, "demo", "compose.yaml")
			started := make(chan struct{}, 2)
			stopped := make(chan struct{}, 2)
			a.engine = &statsEngine{stats: func(ctx context.Context, _ engine.Stack) ([]engine.ContainerStats, error) {
				started <- struct{}{}
				<-ctx.Done()
				stopped <- struct{}{}
				return nil, ctx.Err()
			}}
			commands, outgoing, cancel := statsCommands(t, a)
			attach := protocol.ChannelMessage{Type: "stats.attach", Resource: "demo", Stream: "stats"}
			commands <- attach
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("stats collection did not start immediately")
			}
			switch action {
			case "detach":
				commands <- protocol.ChannelMessage{Type: "stream.detach", Stream: "stats"}
			case "replace":
				commands <- attach
			case "disconnect":
				cancel()
			}
			select {
			case <-stopped:
			case <-time.After(time.Second):
				t.Fatal("in-flight stats sample was not canceled")
			}
			if "replace" == action {
				select {
				case <-started:
				case <-time.After(time.Second):
					t.Fatal("replacement stats collection did not start")
				}
			}
			cancel()
			select {
			case message := <-outgoing:
				t.Fatalf("canceled stats emitted an event: %+v", message)
			default:
			}
		})
	}
}

func TestChannelStatsErrors(t *testing.T) {
	a, _ := fixture(t)
	seed(t, a, "demo", "compose.yaml")
	dir := seed(t, a, "removed", "compose.yaml")
	if err := os.Remove(filepath.Join(dir, "compose.yaml")); nil != err {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	const command = "compose ps"
	a.engine = &statsEngine{stats: func(context.Context, engine.Stack) ([]engine.ContainerStats, error) {
		return nil, &engine.Error{
			Code:      502,
			Message:   "Could not load stack statistics.",
			Cause:     errors.New("private-runtime-secret"),
			Operation: command,
		}
	}}
	commands, outgoing, _ := statsCommands(t, a)
	for _, test := range []struct {
		resource, stream string
		status           int
	}{
		{"demo", "", 400},
		{"", "stats", 400},
		{"missing", "stats", 404},
		{"removed", "stats", 404},
		{"../private", "stats", 400},
		{"demo", "stats", 502},
	} {
		commands <- protocol.ChannelMessage{Type: "stats.attach", Resource: test.resource, Stream: test.stream}
		select {
		case message := <-outgoing:
			if "stream.error" != message.Type || test.stream != message.Stream || test.status != message.Status || "" == message.Error ||
				strings.Contains(message.Error, "private") {
				t.Fatalf("stats error: %+v", message)
			}
		case <-time.After(time.Second):
			t.Fatal("stats error missing")
		}
	}
	if strings.Contains(logs.String(), "private-runtime-secret") {
		t.Fatal("stats diagnostics exposed a runtime secret")
	}
	if !strings.Contains(logs.String(), "demo") || !strings.Contains(logs.String(), a.config.Global.Engine) ||
		!strings.Contains(logs.String(), a.config.Global.NodeID) || !strings.Contains(logs.String(), command) {
		t.Fatal("stats diagnostic omitted stack, engine, node or command")
	}
}

func TestChannelStatsShared(t *testing.T) {
	a, _ := fixture(t)
	seed(t, a, "demo", "compose.yaml")
	a.engine = &statsEngine{Driver: a.engine, stats: func(context.Context, engine.Stack) ([]engine.ContainerStats, error) {
		return []engine.ContainerStats{{ID: "demo-id", Name: "demo-web-1", CPU: "1%"}}, nil
	}}
	server := channelServer(t, a)
	conn := openChannel(t, server)
	channelSend(t, conn, protocol.ChannelMessage{Type: "stats.attach", Resource: "demo", Stream: "stats"})
	peer := openChannel(t, server)
	channelSend(t, peer, protocol.ChannelMessage{Type: "stats.attach", Resource: "demo", Stream: "stats"})
	var payload struct {
		Containers []engine.ContainerStats `json:"containers"`
	}
	message := channelUntil(t, conn, "stream.event", "stack.stats")
	if "stats" != message.Stream || nil != json.Unmarshal(message.Payload, &payload) || 1 != len(payload.Containers) ||
		"demo-id" != payload.Containers[0].ID {
		t.Fatalf("channel stats payload: %+v", message)
	}
	shared := channelUntil(t, peer, "stream.event", "stack.stats")
	if "stats" != shared.Stream || nil != json.Unmarshal(shared.Payload, &payload) || 1 != len(payload.Containers) ||
		"demo-id" != payload.Containers[0].ID {
		t.Fatalf("shared channel stats payload: %+v", shared)
	}
	channelSend(t, conn, protocol.ChannelMessage{Type: "stream.detach", Stream: "stats"})
	channelSend(t, peer, protocol.ChannelMessage{Type: "stream.detach", Stream: "stats"})
}

func TestStatsStall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := fixture(t)
		seed(t, a, "demo", "compose.yaml")
		a.engine = &statsEngine{stats: func(context.Context, engine.Stack) ([]engine.ContainerStats, error) {
			return []engine.ContainerStats{{ID: "one", Name: "demo-web-1", CPU: "1%"}}, nil
		}}
		sampler, sub := a.subscribeStats("demo")
		// Virtual time: the subscriber never reads, so the shared queue fills
		// and the stream stalls instead of drifting silently.
		time.Sleep(150 * time.Second)
		err := a.watchStats(context.Background(), "demo", sampler, sub, func(streamEvent) bool { return true })
		apiErr, ok := errors.AsType[*apiError](err)
		if !ok || 502 != apiErr.code {
			t.Fatalf("stalled stats stream: %v", err)
		}
		a.mu.Lock()
		_, running := a.samplers["demo"]
		a.mu.Unlock()
		if running {
			t.Fatal("stalled subscriber left the sampler running")
		}
	})
}
