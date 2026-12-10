package python

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// uvProjectEnvironmentPrefix leads the line uv sync --dry-run prints to say
// which environment it would sync into.
const uvProjectEnvironmentPrefix = "Would use project environment at: "

// HasVenv reports whether pm creates a virtualenv for the project, as opposed
// to installing into the Python it runs under.
func (pm PackageManager) HasVenv() bool {
	switch pm {
	case Poetry, Pipenv, UV:
		return true
	default:
		return false
	}
}

// Venv returns the absolute path of the virtualenv pm made for the project in
// appDir, asking pm rather than reconstructing the path from its settings. It
// errors when pm has no virtualenv for the project, can't report it, or
// reports one that doesn't exist.
//
// uv has no command that only reports the environment, so this reads the
// answer from a dry-run sync, which resolves the same workspace root and
// UV_PROJECT_ENVIRONMENT as the install did and changes nothing.
func Venv(ctx context.Context, pm PackageManager, appDir string) (string, error) {
	var args []string
	switch pm {
	case Poetry:
		args = []string{"env", "info", "--path"}
	case Pipenv:
		args = []string{"--venv"}
	case UV:
		args = []string{"sync", "--dry-run", "--frozen", "--offline"}
	default:
		return "", fmt.Errorf("%s has no virtualenv", pm)
	}

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, pm.Binary(), args...) //nolint:gosec // the binary is one of a fixed, known set of package managers
	cmd.Dir = appDir
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", pm.Binary(), strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}

	venv := firstLine(stdout.String())
	if pm == UV {
		venv = uvEnvironment(stderr.String())
		if venv == "" {
			venv = uvEnvironment(stdout.String())
		}
	}
	if venv == "" {
		return "", fmt.Errorf("%s did not report a virtualenv", pm)
	}
	if !filepath.IsAbs(venv) {
		return "", fmt.Errorf("%s reported %q, which is not an absolute path", pm, venv)
	}
	if info, err := os.Stat(venv); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s reported %q, which is not a directory that exists", pm, venv)
	}
	return venv, nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

func uvEnvironment(output string) string {
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		if path, ok := strings.CutPrefix(scanner.Text(), uvProjectEnvironmentPrefix); ok {
			return strings.TrimSpace(path)
		}
	}
	return ""
}
