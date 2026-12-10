package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/circleci-functions/toolkit/functionyaml"
	"github.com/circleci-functions/toolkit/sdk"

	"github.com/circleci-functions/setup-python/python"
)

// outputs are the values the install and install-packages commands hand to later
// steps in the job, read with ${{ steps.<id>.outputs.<name> }}.
var outputs = []functionyaml.Output{
	{Name: "version", Type: "string", Description: "The exact Python version installed or, when none was asked for, found on PATH, such as 3.13.1, or 3.13.1t for a free-threaded build, not the version spec that was asked for."},
	{Name: "path", Type: "string", Description: "The root directory of the Python install, whether installed or found on PATH."},
	{Name: "venv", Type: "string", Description: "The absolute path of the project's virtualenv, set only by install-packages, for poetry, pipenv and uv. It is set after a failed install too, as long as the virtualenv exists."},
}

// setOutputs sets the outputs of an install of Python version at root. A run
// outside a job is not an error.
func setOutputs(ctx context.Context, client *sdk.Client, version, root string) error {
	if err := setOutput(ctx, client, "version", version); err != nil {
		return err
	}
	return setOutput(ctx, client, "path", root)
}

func setOutput(ctx context.Context, client *sdk.Client, name string, value any) error {
	err := client.SetOutput(ctx, name, value)
	if err != nil && !errors.Is(err, sdk.ErrNoServer) && !errors.Is(err, sdk.ErrOutputsUnavailable) {
		return fmt.Errorf("set output %s: %w", name, err)
	}
	return nil
}

// setVenvOutput sets the venv output to the virtualenv pm made for the project
// in appDir. A package manager with no virtualenv, one that isn't on PATH, or
// one that can't report it leaves the output unset: a warning, never a failure.
func setVenvOutput(ctx context.Context, client *sdk.Client, pm python.PackageManager, appDir string) error {
	if !pm.HasVenv() {
		return nil
	}
	if _, err := exec.LookPath(pm.Binary()); err != nil {
		return nil
	}
	venv, err := python.Venv(ctx, pm, appDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "setup-python: warning: not setting the venv output: %v\n", err)
		return nil
	}
	return setOutput(ctx, client, "venv", venv)
}
