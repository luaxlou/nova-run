package portprobe

import (
	"reflect"
	"testing"

	gopsutilnet "github.com/shirou/gopsutil/v3/net"
)

func TestNormalizePortsSortsAndDeduplicates(t *testing.T) {
	got := normalizePorts([]int{8080, 3000, 8080, 0, -1})
	want := []int{3000, 8080}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizePorts()=%v want=%v", got, want)
	}
}

func TestListeningPortsFromConnectionsUsesOnlyTCPListeners(t *testing.T) {
	connections := []gopsutilnet.ConnectionStat{
		{Status: "LISTEN", Laddr: gopsutilnet.Addr{Port: 8080}},
		{Status: "listen", Laddr: gopsutilnet.Addr{Port: 3000}},
		{Status: "ESTABLISHED", Laddr: gopsutilnet.Addr{Port: 9000}},
	}
	want := []int{3000, 8080}
	if got := listeningPortsFromConnections(connections); !reflect.DeepEqual(got, want) {
		t.Fatalf("listeningPortsFromConnections()=%v want=%v", got, want)
	}
}
