package engine

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type shellCommand func(string, ...string) Command

const busyBoxDir = "/.dcompose-shell-"

func CheckShell(ctx context.Context, run Run, command shellCommand, container, shell string) error {
	const check = `[ -r /proc/self/environ ] && command -v tr >/dev/null && command -v "$1" >/dev/null || exit 42`
	_, _, err := run(ctx, command("", "exec", container, "sh", "-c", check, "dcompose-check", shell))
	if nil == err {
		return nil
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		switch exit.ExitCode() {
		case 42, 126, 127:
			return &Error{Code: 422, Message: "Shell requires Linux /proc, sh, tr and the selected shell.", Cause: err}
		}
	}
	return &Error{Code: 502, Message: "Could not check the container shell.", Cause: err}
}

// Stage relative links before copying so the container's default user needs
// only read and execute permissions, even when the image has no /tmp.
func stageBusyBox(dir, source string) error {
	data, err := os.ReadFile(source)
	if nil != err {
		return err
	}
	if err := os.Mkdir(dir, 0755); nil != err {
		return err
	}
	if err := os.Chmod(dir, 0755); nil != err {
		return err
	}
	binary := filepath.Join(dir, "busybox")
	if err := os.WriteFile(binary, data, 0755); nil != err {
		return err
	}
	if err := os.Chmod(binary, 0755); nil != err {
		return err
	}
	const applets = `ash awk basename cat chmod chown cp cut date df dirname du echo env find free grep head id ip kill less
	ln ls mkdir more mount mv nc netstat nslookup ping ps pwd readlink rm rmdir sed sh sleep sort stat tail tar top touch tr
	uname uniq uptime vi wc wget which whoami xargs`
	for name := range strings.FieldsSeq(applets) {
		if err := os.Symlink("busybox", filepath.Join(dir, name)); nil != err {
			return err
		}
	}
	return nil
}

func InstallBusyBox(ctx context.Context, run Run, command shellCommand, container, id, source string) error {
	tmp, err := os.MkdirTemp("", "dcompose-shell-")
	dir := busyBoxDir + id
	local := filepath.Join(tmp, filepath.Base(dir))
	if nil == err {
		defer func() { _ = os.RemoveAll(tmp) }()
		err = stageBusyBox(local, source)
	}
	if nil != err {
		return &Error{Code: 500, Message: "Could not prepare BusyBox on the agent.", Cause: err}
	}
	if _, _, err := run(ctx, command("", "cp", local, container+":/")); nil != err {
		// A cancelled copy can leave a partial directory. Removal is possible
		// only if the binary itself made it into the container intact.
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _, removeErr := run(cleanup, command("", "exec", "--user", "0", container, dir+"/busybox", "rm", "-rf", dir))
		return &Error{
			Code:    502,
			Message: "Could not copy BusyBox into the container. Check that its root filesystem is writable.",
			Cause:   errors.Join(err, removeErr),
		}
	}
	return nil
}

func BusyBoxShell(command shellCommand, container, id, marker string) Command {
	dir := busyBoxDir + id
	// A short first prompt yields a cursor report like ESC[1;5R. BusyBox
	// can misread it as a function key and swallow the first pasted input.
	script := `export PATH="$1${PATH:+:$PATH}"
export PS1='busybox:\w \$ '
[ -r /proc/self/environ ] && "$1/busybox" tr a a </dev/null || exit 125
printf '\036%s\037\n' "$` + marker + `"
exec "$1/busybox" sh -i`
	return command("", "exec", "-it", "--detach-keys=", "--env", marker+"="+id,
		"--env", "TERM=xterm-256color", container, dir+"/busybox", "sh", "-c", script, "dcompose-shell", dir)
}

func CleanupShell(ctx context.Context, run Run, command shellCommand, container, shell, id, cleanup string) error {
	dir := busyBoxDir + id
	// Container root may not read another user's /proc/*/environ. Stop jobs
	// as the shell user, then use root to remove the directory under /.
	stop := command("", "exec", container, "sh", "-c", cleanup, "dcompose-cleanup", id)
	if "busybox" == shell {
		script := "export PATH=\"$2\"\n" + cleanup
		stop = command("", "exec", container, dir+"/busybox", "sh", "-c", script, "dcompose-cleanup", id, dir)
	}
	// Do not retain or log environment, terminal contents, or cleanup output.
	_, _, err := run(ctx, stop)
	if nil == err && "busybox" == shell {
		_, _, err = run(ctx, command("", "exec", "--user", "0", container, dir+"/busybox", "rm", "-rf", dir))
	}
	if nil == err {
		return nil
	}
	// A stopped or removed container cannot retain exec processes.
	running, _, probeErr := run(ctx, command("", "ps", "--quiet", "--no-trunc", "--filter", "id="+container))
	if nil == probeErr && "" == strings.TrimSpace(string(running)) {
		return nil
	}
	return err
}
