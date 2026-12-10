package clitest_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
	"gotest.tools/v3/skip"
)

func TestCLI_InstallPackages_SetsVenvOutput(t *testing.T) {
	skip.If(t, runtime.GOOS == "windows", "the stubs are shell scripts")

	tests := []struct {
		name        string
		tool        string
		wantLookup  string
		failInstall bool
	}{
		{name: "poetry", tool: "poetry", wantLookup: "poetry env info --path"},
		{name: "pipenv", tool: "pipenv", wantLookup: "pipenv --venv"},
		{name: "uv", tool: "uv", wantLookup: "uv sync --dry-run --frozen --offline"},
		{name: "poetry, install fails", tool: "poetry", wantLookup: "poetry env info --path", failInstall: true},
		{name: "pipenv, install fails", tool: "pipenv", wantLookup: "pipenv --venv", failInstall: true},
		{name: "uv, install fails", tool: "uv", wantLookup: "uv sync --dry-run --frozen --offline", failInstall: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, run := sandbox(t)
			env, logPath := stubTools(t, append(pythonStubs, tc.tool)...)
			venv := t.TempDir()
			stubVenvTool(t, env, tc.tool, venv, tc.failInstall)

			out, err := run(t, env, "install-packages", "--app-dir", copyFixture(t, tc.tool), "--package-manager", tc.tool, "--cache=false")
			if tc.failInstall {
				assert.Assert(t, err != nil, "expected a non-zero exit; output: %s", out)
			} else {
				assert.NilError(t, err, "output: %s", out)
			}

			assert.Check(t, cmp.DeepEqual(s.Cache.Outputs(), map[string]any{"venv": venv}))
			calls := stubCalls(t, logPath)
			assert.Equal(t, calls[len(calls)-1], tc.wantLookup, "calls: %v", calls)
		})
	}
}

func TestCLI_InstallPackages_VenvOutputUnsetWithoutAVenv(t *testing.T) {
	skip.If(t, runtime.GOOS == "windows", "the stubs are shell scripts")

	tests := []struct {
		name        string
		venv        func(t *testing.T) string
		failInstall bool
		wantWarning string
		notUV       bool
	}{
		{
			name:        "the tool has no virtualenv to report",
			venv:        func(*testing.T) string { return "" },
			wantWarning: "warning: not setting the venv output",
		},
		{
			name:        "the install fails before a virtualenv exists",
			venv:        func(*testing.T) string { return "" },
			failInstall: true,
			wantWarning: "warning: not setting the venv output",
		},
		{
			name:        "the reported path does not exist",
			venv:        func(t *testing.T) string { return filepath.Join(t.TempDir(), "gone") },
			wantWarning: "which is not a directory that exists",
		},
		{
			name:        "the reported path is relative",
			venv:        func(*testing.T) string { return "relative/venv" },
			wantWarning: "which is not an absolute path",
			notUV:       true,
		},
	}
	for _, tool := range []string{"poetry", "pipenv", "uv"} {
		for _, tc := range tests {
			if tc.notUV && tool == "uv" {
				continue
			}
			t.Run(tool+", "+tc.name, func(t *testing.T) {
				s, run := sandbox(t)
				env, _ := stubTools(t, append(pythonStubs, tool)...)
				stubVenvTool(t, env, tool, tc.venv(t), tc.failInstall)

				out, err := run(t, env, "install-packages", "--app-dir", copyFixture(t, tool), "--package-manager", tool, "--cache=false")
				if tc.failInstall {
					assert.Assert(t, err != nil, "expected a non-zero exit; output: %s", out)
				} else {
					assert.NilError(t, err, "output: %s", out)
				}

				assert.Check(t, cmp.Len(s.Cache.Outputs(), 0))
				assert.Check(t, strings.Contains(out, tc.wantWarning), "output: %s", out)
			})
		}
	}
}

func TestCLI_InstallPackages_PipSetsNoVenvOutput(t *testing.T) {
	for _, pm := range []string{"pip", "pip-dist"} {
		t.Run(pm, func(t *testing.T) {
			s, run := sandbox(t)
			env, logPath := stubTools(t, pythonStubs...)

			out, err := run(t, env, "install-packages", "--app-dir", copyFixture(t, pm), "--package-manager", pm, "--cache=false")
			assert.NilError(t, err, "output: %s", out)

			assert.Check(t, cmp.Len(s.Cache.Outputs(), 0))
			assert.Check(t, cmp.Len(stubCalls(t, logPath), 1))
			assert.Check(t, !strings.Contains(out, "venv output"), "output: %s", out)
		})
	}
}

func TestCLI_InstallPackages_UVCachesTheProjectEnvironment(t *testing.T) {
	skip.If(t, runtime.GOOS == "windows", "the stubs are shell scripts")

	tests := []struct {
		name         string
		reported     func(t *testing.T, appDir string) string
		wantLocation func(appDir, reported string) string
	}{
		{
			name:         "where uv reports it, which is not under the app dir",
			reported:     func(t *testing.T, _ string) string { return filepath.Join(t.TempDir(), "workspace-root", ".venv") },
			wantLocation: func(_, reported string) string { return reported },
		},
		{
			name:         "the default location when uv can't report it",
			reported:     func(*testing.T, string) string { return "" },
			wantLocation: func(appDir, _ string) string { return filepath.Join(appDir, ".venv") },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, run := sandbox(t)
			env, _ := stubTools(t, append(pythonStubs, "uv")...)
			appDir := copyFixture(t, "uv")
			reported := tc.reported(t, appDir)
			stubVenvTool(t, env, "uv", reported, false)

			location := tc.wantLocation(appDir, reported)
			assert.NilError(t, os.MkdirAll(location, 0750))
			marker := filepath.Join(location, "marker")
			assert.NilError(t, os.WriteFile(marker, []byte("hit"), 0600))

			args := []string{"install-packages", "--app-dir", appDir, "--package-manager", "uv", "--pypi-cache=false"}
			out, err := run(t, env, args...)
			assert.NilError(t, err, "run 1 (save) output: %s", out)
			assert.Check(t, cmp.Len(s.Cache.SavedKeys(), 1))

			assert.NilError(t, os.RemoveAll(location))
			out, err = run(t, env, args...)
			assert.NilError(t, err, "run 2 (restore) output: %s", out)

			got, err := os.ReadFile(marker) //nolint:gosec // marker is a test temp file
			assert.NilError(t, err, "expected the marker restored from the first run's save; output: %s", out)
			assert.Equal(t, string(got), "hit")
		})
	}
}

func TestCLI_InstallPackages_UVVenvPathOverrideWins(t *testing.T) {
	skip.If(t, runtime.GOOS == "windows", "the stubs are shell scripts")

	_, run := sandbox(t)
	env, logPath := stubTools(t, append(pythonStubs, "uv")...)
	appDir := copyFixture(t, "uv")
	stubVenvTool(t, env, "uv", filepath.Join(t.TempDir(), ".venv"), false)
	scratch := t.TempDir()
	assert.NilError(t, os.WriteFile(filepath.Join(scratch, "marker"), []byte("hit"), 0600))

	out, err := run(t, env, "install-packages", "--app-dir", appDir, "--package-manager", "uv", "--venv-path", scratch, "--pypi-cache=false")
	assert.NilError(t, err, "output: %s", out)
	assert.Check(t, cmp.Equal(strings.Count(strings.Join(stubCalls(t, logPath), "\n"), "--dry-run"), 1), "only the lookup for the venv output should run; calls: %v", stubCalls(t, logPath))
}
