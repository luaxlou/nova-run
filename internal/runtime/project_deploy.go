package runtime

import (
	"context"
	"fmt"
	"os/exec"
)

// CheckProjectDeploy inspects the effective, operator-managed unit before the
// Agent accepts code from a scoped token.
func (c *Controller) CheckProjectDeploy(ctx context.Context, app string) error {
	out, err := exec.CommandContext(ctx, "systemctl", "show", "--all", "--no-pager",
		"--property=Id,LoadState,User,Group,DynamicUser,NoNewPrivileges,ProtectSystem,ProtectHome,PrivateTmp,CapabilityBoundingSet",
		c.serviceName(app)).Output()
	if err != nil {
		return fmt.Errorf("inspect systemd unit: %w", err)
	}
	return checkProjectDeployProperties(parseSystemdProperties(string(out)), app)
}

func checkProjectDeployProperties(props map[string]string, app string) error {
	// Use a distinct dynamic identity per app. An explicit name also lets the
	// operator prepare a unit for a new app before its first upload.
	if props["Id"] != "nova@"+app+".service" || props["LoadState"] != "loaded" || props["User"] != "nova-"+app ||
		props["DynamicUser"] != "yes" || props["NoNewPrivileges"] != "yes" ||
		props["ProtectSystem"] != "strict" || props["ProtectHome"] != "yes" ||
		(props["PrivateTmp"] != "yes" && props["PrivateTmp"] != "disconnected") {
		return fmt.Errorf("systemd unit lacks the project deployment isolation settings")
	}
	if group, reported := props["Group"]; !reported || (group != "" && group != "nova-"+app) {
		return fmt.Errorf("systemd unit must use the app's own group")
	}
	if capabilities, reported := props["CapabilityBoundingSet"]; !reported || capabilities != "" {
		return fmt.Errorf("systemd unit must have an empty capability bounding set")
	}
	return nil
}
