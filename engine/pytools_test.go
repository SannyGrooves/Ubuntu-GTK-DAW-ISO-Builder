package engine

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
)

// The tools the image gets (D-046) come with Python tests; go test runs them, so one command
// checks the whole repository.
func TestPythonTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the tools run in the image and use Linux interfaces (/proc, fcntl, links)")
	}
	py := python(t)
	for _, dir := range []string{"lib", "tuning", "windows"} {
		t.Run(dir, func(t *testing.T) {
			cmd := exec.Command(py, "-m", "unittest", "discover", "-s", "tests")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "PYTHONPATH=.", "PYTHONDONTWRITEBYTECODE=1")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
		})
	}
}
