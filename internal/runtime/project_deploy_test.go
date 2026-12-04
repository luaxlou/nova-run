package runtime

import (
	"maps"
	"testing"
)

func TestProjectDeployRejectsMissingIsolation(t *testing.T) {
	valid := map[string]string{
		"Id": "nova@api.service", "LoadState": "loaded", "User": "nova-api", "Group": "", "DynamicUser": "yes",
		"NoNewPrivileges": "yes", "ProtectSystem": "strict", "ProtectHome": "yes",
		"PrivateTmp": "disconnected", "CapabilityBoundingSet": "",
	}
	if err := checkProjectDeployProperties(valid, "api"); err != nil {
		t.Fatal(err)
	}
	for prop := range valid {
		t.Run(prop, func(t *testing.T) {
			props := maps.Clone(valid)
			delete(props, prop)
			if err := checkProjectDeployProperties(props, "api"); err == nil {
				t.Fatal("allowed deployment with missing isolation property")
			}
		})
	}
	for prop, value := range map[string]string{"User": "root", "Group": "root", "CapabilityBoundingSet": "cap_sys_admin"} {
		props := maps.Clone(valid)
		props[prop] = value
		if err := checkProjectDeployProperties(props, "api"); err == nil {
			t.Errorf("allowed deployment with %s=%s", prop, value)
		}
	}
}
