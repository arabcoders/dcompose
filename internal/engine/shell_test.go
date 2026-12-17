package engine_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/arabcoders/dcompose/internal/engine"
)

func TestCheckShell(t *testing.T) {
	t.Setenv("CONTAINER_HOST", "")
	for _, runtime := range []string{"docker", "podman"} {
		t.Run(runtime, func(t *testing.T) {
			var failure error
			driver := testDriver(runtime, func(_ context.Context, cmd engine.Command) ([]byte, []byte, error) {
				if runtime != cmd.Program || !slices.Equal(cmd.Args[:4], []string{"exec", "container", "sh", "-c"}) {
					t.Fatalf("probe: %+v", cmd)
				}
				if nil != failure {
					return nil, nil, failure
				}
				return nil, nil, exec.Command("sh", cmd.Args[3:]...).Run()
			})
			if err := driver.CheckShell(t.Context(), "container", "sh"); nil != err {
				t.Fatal(err)
			}
			for _, test := range []struct {
				failure error
				code    int
			}{
				{nil, 422},
				{exec.Command("sh", "-c", "exit 127").Run(), 422},
				{errors.New("engine unavailable"), 502},
			} {
				failure = test.failure
				err := driver.CheckShell(t.Context(), "container", "missing-test-shell")
				if api, ok := errors.AsType[*engine.Error](err); !ok || test.code != api.Code {
					t.Fatalf("probe: %v, want %d", err, test.code)
				}
			}
		})
	}
}

func TestBusyBox(t *testing.T) {
	t.Setenv("CONTAINER_HOST", "")
	const dir = "/.dcompose-shell-session"
	const binary = dir + "/busybox"
	source := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(source, []byte("binary"), 0600); nil != err {
		t.Fatal(err)
	}
	for _, test := range []struct{ runtime, marker string }{
		{"docker", "DOCKER_NODE_SHELL_ID"},
		{"podman", "DCOMPOSE_SHELL_ID"},
	} {
		t.Run(test.runtime, func(t *testing.T) {
			var local string
			var calls []engine.Command
			driver := testDriver(test.runtime, func(_ context.Context, cmd engine.Command) ([]byte, []byte, error) {
				calls = append(calls, cmd)
				if test.runtime != cmd.Program {
					t.Fatalf("program: %+v", cmd)
				}
				if "cp" == cmd.Args[0] {
					local = cmd.Args[1]
					if filepath.Base(dir) != filepath.Base(local) || "container:/" != cmd.Args[2] {
						t.Fatalf("copy: %+v", cmd)
					}
					for _, path := range []string{local, filepath.Join(local, "busybox")} {
						if info, err := os.Stat(path); nil != err || 0755 != info.Mode().Perm() {
							t.Fatalf("permissions: %v %v", info, err)
						}
					}
					if data, err := os.ReadFile(filepath.Join(local, "ls")); nil != err || "binary" != string(data) {
						t.Fatalf("applet: %q %v", data, err)
					}
					if target, err := os.Readlink(filepath.Join(local, "tr")); nil != err || "busybox" != target {
						t.Fatalf("link: %q %v", target, err)
					}
				}
				return nil, nil, nil
			})
			if err := driver.InstallBusyBox(t.Context(), "container", "session", source); nil != err {
				t.Fatal(err)
			}
			if _, err := os.Stat(local); "" == local || !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("staging cleanup: %q %v", local, err)
			}
			cmd := driver.Shell("container", "busybox", "session")
			want := []string{
				"exec",
				"-it",
				"--detach-keys=",
				"--env",
				test.marker + "=session",
				"--env",
				"TERM=xterm-256color",
				"container",
				binary,
				"sh",
				"-c",
			}
			if !slices.Equal(cmd.Args[:11], want) || !strings.Contains(cmd.Args[11], "$"+test.marker) || dir != cmd.Args[13] {
				t.Fatalf("shell: %+v", cmd)
			}
			if err := driver.CleanupShell(t.Context(), "container", "busybox", "session"); nil != err {
				t.Fatal(err)
			}
			args := calls[1].Args
			if !slices.Equal(args[:5], []string{"exec", "container", binary, "sh", "-c"}) ||
				!strings.Contains(args[5], "\n"+test.marker+"=$1\n") ||
				!slices.Equal(args[7:], []string{"session", dir}) {
				t.Fatalf("cleanup: %q", args)
			}
			if !slices.Equal(calls[2].Args, []string{"exec", "--user", "0", "container", binary, "rm", "-rf", dir}) {
				t.Fatalf("removal: %q", calls[2].Args)
			}
		})
	}
}

func TestBusyBoxFailure(t *testing.T) {
	t.Setenv("CONTAINER_HOST", "")
	failure := errors.New("copy failed")
	var calls []engine.Command
	driver := testDriver("docker", func(_ context.Context, cmd engine.Command) ([]byte, []byte, error) {
		calls = append(calls, cmd)
		return nil, nil, failure
	})
	source := filepath.Join(t.TempDir(), "source")
	if err := driver.InstallBusyBox(t.Context(), "container", "id", source); !errors.Is(err, os.ErrNotExist) || 0 != len(calls) {
		t.Fatalf("missing source: %v %v", err, calls)
	}
	if err := os.WriteFile(source, []byte("binary"), 0600); nil != err {
		t.Fatal(err)
	}
	err := driver.InstallBusyBox(t.Context(), "container", "id", source)
	want := []string{"exec", "--user", "0", "container", "/.dcompose-shell-id/busybox", "rm", "-rf", "/.dcompose-shell-id"}
	if !errors.Is(err, failure) || 2 != len(calls) || !slices.Equal(calls[1].Args, want) {
		t.Fatalf("failed copy: %v %v", err, calls)
	}
}
