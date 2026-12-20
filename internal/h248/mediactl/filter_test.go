package mediactl

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/h248"
	"github.com/yuu-biz/ims-practice/internal/h248/h248test"
)

// filterOf is the gm/saf of the LocalControl descriptor of the command
// for side in the first request of ds whose first command is c, or
// "none".
func filterOf(t *testing.T, ds []h248test.Datagram, c h248.Command, side agw.TerminationID) string {
	t.Helper()
	for _, cmd := range firstRequest(t, ds, c).Actions[0].Commands {
		if !strings.Contains(string(cmd.TerminationID), "/"+string(side)+"/") {
			continue
		}
		if cmd.Media == nil || cmd.Media.OneStream == nil || cmd.Media.OneStream.LocalControl == nil {
			return "none"
		}
		for _, p := range cmd.Media.OneStream.LocalControl.PropertyParms {
			if p.Name == propertyFilter {
				return p.Value.Text
			}
		}
		return "none"
	}
	t.Fatalf("no %s of %s", c, side)
	return ""
}

func asked(f *bool) string {
	if f == nil {
		return "nil"
	}
	return fmt.Sprint(*f)
}

// Remote Source Address Filtering, as the Controller asks for it on the
// wire, gm/saf in the LocalControl descriptor (TS 29.334 Table
// 5.14.3.4.1), and as the Gateway hands it to the relay. A filter with
// an address of its own is not sent: Iq has no property for it.
func TestIqFilterOfAnAddAndAModify(t *testing.T) {
	b := newTestbed(t, ControllerConfig{})
	b.waitRegistered(t)
	on, off := true, false
	tests := []struct {
		name    string
		request agw.TerminationRequest
		wire    string
		relay   string
	}{
		{"none", agw.TerminationRequest{}, "none", "nil"},
		{"on", agw.TerminationRequest{RemoteSourceAddressFiltering: &on}, "ON", "true"},
		{"off", agw.TerminationRequest{RemoteSourceAddressFiltering: &off}, "OFF", "false"},
		{"on an address of its own", agw.TerminationRequest{RemoteSourceAddressFiltering: &on, RemoteSourceAddress: netip.MustParseAddr("192.0.2.1")}, "none", "nil"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			before := len(b.net.Datagrams())
			add := tt.request
			add.ID = agw.Access
			c, err := b.controller.Add(ctx, add, agw.TerminationRequest{ID: agw.Core})
			if err != nil {
				t.Fatal(err)
			}
			if got := filterOf(t, b.net.Datagrams()[before:], h248.Add, agw.Access); got != tt.wire {
				t.Errorf("the Add carries gm/saf %s, want %s", got, tt.wire)
			}
			if got := asked(b.relay.newest().requests[agw.Access][0].RemoteSourceAddressFiltering); got != tt.relay {
				t.Errorf("the relay was asked for the filter %s on the Add, want %s", got, tt.relay)
			}

			before = len(b.net.Datagrams())
			if err := b.controller.Modify(ctx, c.ID, agw.Access, tt.request); err != nil {
				t.Fatal(err)
			}
			if tt.relay == "nil" {
				return
			}
			if got := filterOf(t, b.net.Datagrams()[before:], h248.Modify, agw.Access); got != tt.wire {
				t.Errorf("the Modify carries gm/saf %s, want %s", got, tt.wire)
			}
			requests := b.relay.newest().requests[agw.Access]
			if got := asked(requests[len(requests)-1].RemoteSourceAddressFiltering); got != tt.relay {
				t.Errorf("the relay was asked for the filter %s on the Modify, want %s", got, tt.relay)
			}
		})
	}
}
