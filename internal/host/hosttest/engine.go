package hosttest

import (
	"fmt"
	"io"
	"path"
	"strings"
	"sync"

	"isobuilder/internal/host"
)

// Engine is a fake build environment that answers engine scripts with progress lines and
// serves report files, for tests of the wizard and the CLI without root, ISOs or QEMU.
type Engine struct {
	*Fake
	mu sync.Mutex
	// Reports maps a report file name (analysis.json, boot-bios.json, ...) to its content.
	Reports map[string]string
	// Fail names a script that fails with FailMessage.
	Fail, FailMessage string
	// Ran lists the scripts that ran, in order.
	Ran []string
	// Sandboxes counts the build sandboxes started.
	Sandboxes int
	// Hook, when set, is called before each script (for cancel tests).
	Hook func(script string)
}

// NewEngine returns a fake engine with root access and an empty report set.
func NewEngine() *Engine {
	e := &Engine{Fake: New(), Reports: map[string]string{}}
	e.Fake.Default = &Response{Func: e.run}
	return e
}

func (e *Engine) run(cmd host.Command) (int, error) {
	a := cmd.Args
	switch {
	case len(a) >= 5 && a[0] == "bash" && a[1] == "-c" && a[3] == "isobuilder-sandbox":
		// The build sandbox keeper (internal/build Lock): ready at once, then wait for EOF.
		if !cmd.Root {
			return 1, fmt.Errorf("sandbox started without root")
		}
		e.mu.Lock()
		e.Sandboxes++
		e.mu.Unlock()
		fmt.Fprintf(cmd.Stdout, "sandbox|ready|4242\n")
		if cmd.Stdin != nil {
			_, _ = io.Copy(io.Discard, cmd.Stdin)
		}
		fmt.Fprintf(cmd.Stdout, "sandbox|passed|namespace closed\n")
		return 0, nil
	case len(a) >= 2 && a[0] == "bash" && strings.HasSuffix(a[1], ".sh"):
		script := path.Base(a[1])
		if !cmd.Root {
			return 1, fmt.Errorf("engine script %s run without root", script)
		}
		e.mu.Lock()
		e.Ran = append(e.Ran, script)
		hook := e.Hook
		e.mu.Unlock()
		if hook != nil {
			hook(script)
		}
		stage := strings.TrimSuffix(script, ".sh")
		if script == e.Fail {
			fmt.Fprintf(cmd.Stdout, "%s|running|work\nlog line\n%s|failed|%s\n", stage, stage, e.FailMessage)
			return 1, nil
		}
		fmt.Fprintf(cmd.Stdout, "%s|running|work\n%s|passed|ok\n", stage, stage)
		return 0, nil
	case len(a) == 2 && a[0] == "cat" && strings.Contains(a[1], "/report/"):
		e.mu.Lock()
		r, ok := e.Reports[path.Base(a[1])]
		e.mu.Unlock()
		if !ok {
			if cmd.Stderr != nil {
				fmt.Fprintf(cmd.Stderr, "cat: %s: No such file or directory\n", a[1])
			}
			return 1, nil
		}
		fmt.Fprint(cmd.Stdout, r)
		return 0, nil
	}
	return 0, nil
}

// Scripts returns the scripts run so far.
func (e *Engine) Scripts() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.Ran...)
}
