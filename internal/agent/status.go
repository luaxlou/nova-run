package agent

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/luaxlou/glow-ops/internal/artifact"
	"github.com/luaxlou/glow-ops/internal/deploy"
	"github.com/luaxlou/glow-ops/internal/portprobe"
	"github.com/luaxlou/glow-ops/internal/runtime"
)

func resolveAppStatus(appRoot, name string, processStatus func(string) (runtime.Status, error)) (runtime.Status, error) {
	appDir := filepath.Join(appRoot, name)
	version, hasVersion, err := deploy.CurrentVersion(appRoot, name)
	if err != nil {
		return runtime.Status{}, err
	}
	if _, err := os.Stat(appDir); err != nil {
		if os.IsNotExist(err) {
			status, err := processStatus(name)
			return addStatusHost(status), err
		}
		return runtime.Status{}, err
	}
	if !artifact.HasRunBinary(appDir) {
		status := runtime.Status{
			State:    "deployed",
			SubState: "static",
			PID:      "0",
			Started:  "n/a",
			ExitCode: "0",
		}
		if hasVersion {
			status.Version = version
		}
		return addStatusHost(status), nil
	}
	status, err := processStatus(name)
	if err != nil {
		return runtime.Status{}, err
	}
	if hasVersion {
		status.Version = version
	}
	return addStatusHost(status), nil
}

func addStatusHost(status runtime.Status) runtime.Status {
	status.Host, _ = os.Hostname()
	if status.State == "active" && status.SubState == "running" {
		pid, _ := strconv.Atoi(status.PID)
		status.Ports = portprobe.Listening(pid)
	}
	return status
}
