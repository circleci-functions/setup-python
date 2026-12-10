package python

import (
	"testing"

	"gotest.tools/v3/assert"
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
		{name: "would create one", output: "Would create project environment at: /work/.venv\n", want: ""},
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
