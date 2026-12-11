package python

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/skip"
)

func TestPackageManager_HasVenv(t *testing.T) {
	for pm, want := range map[PackageManager]bool{Poetry: true, Pipenv: true, UV: true, Pip: false, PipDist: false} {
		assert.Equal(t, pm.HasVenv(), want, pm)
	}
}

func TestUvEnvironment(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   string
	}{
		{name: "existing", output: "Would use project environment at: /work/.venv\nResolved 2 packages in 3ms\n", want: "/work/.venv"},
		{name: "after a notice", output: "Using CPython 3.11.17\nWould use project environment at: /work/my env\n", want: "/work/my env"},
		{name: "an environment it would create", output: "Would create project environment at: /work/.venv\n", want: "/work/.venv"},
		{name: "nothing", output: "", want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, uvEnvironment(tc.output), tc.want)
		})
	}
}

func TestVenv_NoVenv(t *testing.T) {
	_, err := Venv(t.Context(), Pip, t.TempDir())
	assert.ErrorContains(t, err, "no virtualenv")
}

func fakeUV(t *testing.T, script string) {
	t.Helper()
	skip.If(t, runtime.GOOS == "windows", "the fake is a shell script")
	dir := t.TempDir()
	//nolint:gosec // test stub; 0700 so it is executable
	assert.NilError(t, os.WriteFile(filepath.Join(dir, "uv"), []byte("#!/bin/sh\n"+script), 0700))
	t.Setenv("PATH", dir)
}

func TestVenvPathsFor_UV(t *testing.T) {
	appDir := t.TempDir()
	root := t.TempDir()
	tests := []struct {
		name   string
		script string
		env    map[string]string
		want   string
	}{
		{name: "a plain project, shown relative to where uv ran", script: "echo 'Would create project environment at: .venv' >&2", want: filepath.Join(appDir, ".venv")},
		{name: "a plain project with an environment", script: "echo 'Would use project environment at: .venv' >&2", want: filepath.Join(appDir, ".venv")},
		{name: "a workspace member, whose environment is the root's", script: "echo 'Would use project environment at: " + root + "/.venv' >&2", want: filepath.Join(root, ".venv")},
		{name: "an absolute UV_PROJECT_ENVIRONMENT", script: "echo \"Would create project environment at: $UV_PROJECT_ENVIRONMENT\" >&2", env: map[string]string{"UV_PROJECT_ENVIRONMENT": "/opt/venvs/app"}, want: "/opt/venvs/app"},
		{name: "a relative UV_PROJECT_ENVIRONMENT", script: "echo \"Would create project environment at: $UV_PROJECT_ENVIRONMENT\" >&2", env: map[string]string{"UV_PROJECT_ENVIRONMENT": "envs/app"}, want: filepath.Join(appDir, "envs", "app")},
		{name: "uv fails, so the default location", script: "echo 'error: Unable to find lockfile' >&2; exit 2", want: filepath.Join(appDir, ".venv")},
		{name: "uv says nothing useful, so the default location", script: "exit 0", want: filepath.Join(appDir, ".venv")},
		{name: "uv fails with a working directory set", script: "exit 2", env: map[string]string{"CIRCLE_WORKING_DIRECTORY": "/home/circleci/project"}, want: filepath.Join("/home/circleci/project", ".venv")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CIRCLE_WORKING_DIRECTORY", "")
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			fakeUV(t, tc.script)
			got, err := VenvPathsFor(t.Context(), UV, appDir, nil)
			assert.NilError(t, err)
			assert.DeepEqual(t, got, []string{tc.want})
		})
	}
}

func TestVenvPathsFor_Override(t *testing.T) {
	fakeUV(t, "echo 'Would use project environment at: /elsewhere' >&2")
	got, err := VenvPathsFor(t.Context(), UV, t.TempDir(), []string{"/cache/me"})
	assert.NilError(t, err)
	assert.DeepEqual(t, got, []string{"/cache/me"})
}

func TestVenvPathsFor_OtherManagers(t *testing.T) {
	got, err := VenvPathsFor(t.Context(), Pip, t.TempDir(), nil)
	assert.NilError(t, err)
	assert.Equal(t, len(got), 0)
}

func TestVenv_UVRelativeToTheProject(t *testing.T) {
	appDir := t.TempDir()
	assert.NilError(t, os.Mkdir(filepath.Join(appDir, ".venv"), 0750))
	fakeUV(t, "echo 'Would use project environment at: .venv' >&2")
	got, err := Venv(t.Context(), UV, appDir)
	assert.NilError(t, err)
	assert.Equal(t, got, filepath.Join(appDir, ".venv"))
}
