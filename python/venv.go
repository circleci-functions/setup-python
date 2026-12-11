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

// uvProjectEnvironmentPrefixes lead the line uv sync --dry-run prints to say
// which environment it would sync into: one that exists, or one it would
// create.
var uvProjectEnvironmentPrefixes = []string{"Would use project environment at: ", "Would create project environment at: "}

var uvDryRunArgs = []string{"sync", "--dry-run", "--frozen", "--offline"}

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
		args = uvDryRunArgs
	default:
		return "", fmt.Errorf("%s has no virtualenv", pm)
	}

	stdout, stderr, err := runIn(ctx, pm.Binary(), args, appDir)
	if err != nil {
		return "", err
	}

	venv := firstLine(stdout)
	if pm == UV {
		venv = uvEnvironment(stderr)
		if venv == "" {
			venv = uvEnvironment(stdout)
		}
	}
	if venv == "" {
		return "", fmt.Errorf("%s did not report a virtualenv", pm)
	}
	if pm == UV {
		venv = absolute(appDir, venv)
	}
	if !filepath.IsAbs(venv) {
		return "", fmt.Errorf("%s reported %q, which is not an absolute path", pm, venv)
	}
	if info, err := os.Stat(venv); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s reported %q, which is not a directory that exists", pm, venv)
	}
	return venv, nil
}

// UVProjectEnvironment returns the absolute path of the environment uv syncs
// the project in appDir into, whether or not it exists yet: the workspace
// root's, or UV_PROJECT_ENVIRONMENT's, as uv itself resolves them. It needs uv
// on PATH and the project's uv.lock.
func UVProjectEnvironment(ctx context.Context, appDir string) (string, error) {
	stdout, stderr, err := runIn(ctx, UV.Binary(), uvDryRunArgs, appDir)
	if err != nil {
		return "", err
	}
	env := uvEnvironment(stderr)
	if env == "" {
		env = uvEnvironment(stdout)
	}
	if env == "" {
		return "", fmt.Errorf("uv did not report a project environment")
	}
	return absolute(appDir, env), nil
}

// VenvPathsFor returns the directories to cache for pm's virtualenv, as
// VenvPaths does, except that uv's is the project environment uv reports. A uv
// that can't report it falls back to the path VenvPaths gives, so a failed
// lookup never costs the cache.
func VenvPathsFor(ctx context.Context, pm PackageManager, appDir string, override []string) ([]string, error) {
	if pm == UV && len(override) == 0 {
		env, err := UVProjectEnvironment(ctx, appDir)
		if err == nil {
			return []string{env}, nil
		}
		fmt.Fprintf(os.Stderr, "setup-python: warning: find uv's project environment: %v; caching the default location\n", err)
	}
	return VenvPaths(pm, appDir, override)
}

func runIn(ctx context.Context, bin string, args []string, dir string) (stdout, stderr string, err error) {
	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, args...) //nolint:gosec // the binary is one of a fixed, known set of package managers
	cmd.Dir = dir
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		return "", "", fmt.Errorf("%s %s: %w: %s", bin, strings.Join(args, " "), err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), errOut.String(), nil
}

// absolute resolves a path a tool printed against dir, the directory it ran
// in, which is how uv shows a path beneath it.
func absolute(dir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

func uvEnvironment(output string) string {
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		for _, prefix := range uvProjectEnvironmentPrefixes {
			if path, ok := strings.CutPrefix(scanner.Text(), prefix); ok {
				return strings.TrimSpace(path)
			}
		}
	}
	return ""
}
