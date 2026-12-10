package main

import (
	"context"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"

	"github.com/circleci-functions/toolkit/functionyaml"
	"github.com/circleci-functions/toolkit/sdk/sdktest"

	"github.com/circleci-functions/setup-python/python"
)

func TestSetOutputs(t *testing.T) {
	cases := []struct {
		name    string
		version string
		root    string
		want    map[string]any
	}{
		{
			name:    "a release",
			version: "3.13.1",
			root:    "/home/circleci/.cache/setup-python/3.13.1-linux-x86_64-gnu",
			want: map[string]any{
				"version": "3.13.1",
				"path":    "/home/circleci/.cache/setup-python/3.13.1-linux-x86_64-gnu",
			},
		},
		{
			name:    "a free-threaded build",
			version: "3.14.3t",
			root:    "/opt/py",
			want:    map[string]any{"version": "3.14.3t", "path": "/opt/py"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := sdktest.NewServer(t)
			assert.NilError(t, setOutputs(context.Background(), srv.Client(), tc.version, tc.root))
			assert.Check(t, cmp.DeepEqual(srv.Outputs(), tc.want))
		})
	}
}

func TestSetOutputs_OnlyDeclaredOutputs(t *testing.T) {
	srv := sdktest.NewServer(t)
	assert.NilError(t, setOutputs(context.Background(), srv.Client(), "3.13.1", "/opt/py"))

	declared := map[string]string{}
	for _, o := range outputs {
		declared[o.Name] = o.Type
	}
	for name, value := range srv.Outputs() {
		typ, ok := declared[name]
		assert.Check(t, ok, "output %q is set but not declared", name)
		if _, isString := value.(string); typ == "string" {
			assert.Check(t, isString, "output %q is declared string but set as %T", name, value)
		}
	}
}

func TestOutputsAreValid(t *testing.T) {
	err := functionyaml.Validate(functionyaml.Descriptor{Name: "setup-python", Outputs: outputs})
	assert.NilError(t, err)
}

func TestSetOutput_OutputsUnavailable(t *testing.T) {
	srv := sdktest.NewServer(t)
	srv.RefuseOutputs()

	err := setOutput(context.Background(), srv.Client(), outputs[0].Name, "value")
	assert.NilError(t, err)
	assert.Check(t, cmp.Len(srv.Outputs(), 0))
}

func TestVenvOutputIsDeclared(t *testing.T) {
	var found bool
	for _, o := range outputs {
		if o.Name == "venv" {
			found = true
			assert.Check(t, cmp.Equal(o.Type, "string"))
		}
	}
	assert.Check(t, found, "venv is not a declared output")
}

func TestSetVenvOutput_NoVenv(t *testing.T) {
	for _, pm := range []python.PackageManager{python.Pip, python.PipDist} {
		srv := sdktest.NewServer(t)
		assert.NilError(t, setVenvOutput(context.Background(), srv.Client(), pm, t.TempDir()))
		assert.Check(t, cmp.Len(srv.Outputs(), 0))
	}
}
