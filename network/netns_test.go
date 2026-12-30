//go:build linux

package network

import (
	"bytes"
	"ctrz/spec"
	"errors"
	"slices"
	"testing"

	"github.com/google/nftables"
	"github.com/google/nftables/expr"
)

var _ nftController = (*fakeController)(nil)

type fakeController struct {
	calls []string

	delRuleErr    error
	getRulesErr   error
	listChainsErr error
	flushErr      error

	gotRules []*nftables.Rule
	chains   []*nftables.Chain

	pending    []func()
	nextHandle uint64
}

func (f *fakeController) AddRule(r *nftables.Rule) *nftables.Rule {
	f.calls = append(f.calls, "AddRule: " + r.Chain.Name)
	f.pending = append(f.pending, func() {
		c := *r
		f.nextHandle++
		c.Handle = f.nextHandle
		f.gotRules = append(f.gotRules, &c)
	})
	return r
}

func (f *fakeController) DelRule(r *nftables.Rule) error {
	f.calls = append(f.calls, "DelRule: " +r.Chain.Name)
	if f.delRuleErr != nil {
		return f.delRuleErr
	}
	f.pending = append(f.pending, func() {
		f.gotRules = slices.DeleteFunc(f.gotRules, func(x *nftables.Rule) bool {
			return x.Handle == r.Handle
		})
	})
	return nil
}

func (f *fakeController) GetRules(t *nftables.Table, c *nftables.Chain) ([]*nftables.Rule, error) {
	f.calls = append(f.calls, "GetRules: " + c.Name)
	if f.getRulesErr != nil {
		return nil, f.getRulesErr
	}
	var out []*nftables.Rule
	for _, r := range f.gotRules {
		if r.Table.Name == t.Name && r.Chain.Name == c.Name {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeController) ListChains() ([]*nftables.Chain, error) {
	f.calls = append(f.calls, "ListChains")
	return f.chains, f.listChainsErr
}

func (f *fakeController) AddChain(c *nftables.Chain) *nftables.Chain {
	f.calls = append(f.calls, "AddChain: "+ c.Name)
	return c
}

func (f *fakeController) AddTable(t *nftables.Table) *nftables.Table {
	f.calls = append(f.calls, "AddTable: " + t.Name)
	return t
}

func (f *fakeController) DelTable(t *nftables.Table) {
	f.calls = append(f.calls, "DelTable: "+ t.Name)
}

func (f *fakeController) Flush() error {
	f.calls = append(f.calls, "Flush")
	pending := f.pending
	f.pending = nil // a failed batch is dropped, not retried
	if f.flushErr != nil {
		return f.flushErr
	}
	for _, apply := range pending {
		apply()
	}
	return nil
}

func newTestManager(f *fakeController) Manager {
	table := &nftables.Table{Name: "ctrz", Family: nftables.TableFamilyIPv4}
	return Manager{
		Subnet:  "10.200.1.0/24",
		Gateway: "10.200.1.1/24",
		Bridge:  "ctrz-br0",
		Nftables: nft{
			Conn:       f,
			Table:      table,
			Forward:    &nftables.Chain{Name: "forward", Table: table},
			Postruting: &nftables.Chain{Name: "postrouting", Table: table},
		},
	}
}

func ruleIDs(rules []*nftables.Rule) []string {
	var ids []string
	for _, r := range rules {
		ids = append(ids, string(r.UserData))
	}
	return ids
}

func assertIDs(t *testing.T, f *fakeController, want ...string) {
	t.Helper()
	if got := ruleIDs(f.gotRules); !slices.Equal(got, want) {
		t.Fatalf("rules = %q, want %q", got, want)
	}
}

const (
	outboundID = "ctrz:nat:10.200.1.0/24"
	inboundID  = "ctrz:nat:127.0.0.0/8:10.200.1.0/24"
	forwardID  = "ctrz:forward:ctrz-br0"
	returnID   = "ctrz:return:ctrz-br0"
)

var ruleSetups = []struct {
	name string
	run  func(Manager) error
	ids  []string
}{
	{"masquerade", Manager.masquerade, []string{outboundID, inboundID}},
	{"outboundForward", Manager.outboundForward, []string{forwardID}},
	{"allowReturnTraffic", Manager.allowReturnTraffic, []string{returnID}},
}

func TestRuleSetup(t *testing.T) {
	for _, s := range ruleSetups {
		t.Run(s.name, func(t *testing.T) {
			f := &fakeController{}
			m := newTestManager(f)
			if err := s.run(m); err != nil {
				t.Fatalf("first run: %v", err)
			}
			assertIDs(t, f, s.ids...)

			f.calls = nil
			if err := s.run(m); err != nil {
				t.Fatalf("second run: %v", err)
			}
			assertIDs(t, f, s.ids...)
			if slices.Contains(f.calls, "Flush") {
				t.Errorf("second run flushed without changes: %q", f.calls)
			}
		})
	}
}

func TestRuleSetupErrors(t *testing.T) {
	boom := errors.New("boom")
	for _, s := range ruleSetups {
		for name, f := range map[string]*fakeController{
			"GetRules": {getRulesErr: boom},
			"Flush":    {flushErr: boom},
		} {
			t.Run(s.name+"/"+name, func(t *testing.T) {
				if err := s.run(newTestManager(f)); !errors.Is(err, boom) {
					t.Fatalf("err = %v, want %v", err, boom)
				}
				assertIDs(t, f)
			})
		}
	}
}

func TestMasquerade(t *testing.T) {
	t.Run("adds only the missing rule", func(t *testing.T) {
		for _, existing := range []string{outboundID, inboundID} {
			f := &fakeController{nextHandle: 1}
			m := newTestManager(f)
			f.gotRules = []*nftables.Rule{{
				Table: m.Nftables.Table, Chain: m.Nftables.Postruting,
				UserData: []byte(existing), Handle: 1,
			}}
			if err := m.masquerade(); err != nil {
				t.Fatal(err)
			}
			got := ruleIDs(f.gotRules)
			slices.Sort(got)
			want := []string{outboundID, inboundID}
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("existing %q: rules = %q, want %q", existing, got, want)
			}
		}
	})

	t.Run("subnet change adds new rules", func(t *testing.T) {
		f := &fakeController{}
		m := newTestManager(f)
		if err := m.masquerade(); err != nil {
			t.Fatal(err)
		}
		m.Subnet = "10.200.2.0/24"
		if err := m.masquerade(); err != nil {
			t.Fatal(err)
		}
		assertIDs(t, f, outboundID, inboundID,
			"ctrz:nat:10.200.2.0/24", "ctrz:nat:127.0.0.0/8:10.200.2.0/24")
	})

	for _, subnet := range []string{"", "10.200.1.0", "10.200.0.0/16", "10.200.1.0/25", "fd00::/64"} {
		t.Run("rejects "+subnet, func(t *testing.T) {
			f := &fakeController{}
			m := newTestManager(f)
			m.Subnet = subnet
			if err := m.masquerade(); err == nil {
				t.Fatal("expected an error")
			}
			if len(f.calls) != 0 {
				t.Errorf("nftables was touched: %q", f.calls)
			}
		})
	}
}

func TestForwardRulesMatchWholeInterfaceName(t *testing.T) {
	f := &fakeController{}
	m := newTestManager(f)
	if err := m.outboundForward(); err != nil {
		t.Fatal(err)
	}
	if err := m.allowReturnTraffic(); err != nil {
		t.Fatal(err)
	}
	want := make([]byte, 16)
	copy(want, m.Bridge)
	for _, r := range f.gotRules {
		// Exprs[0] loads the interface name, Exprs[1] compares it.
		cmp, ok := r.Exprs[1].(*expr.Cmp)
		if !ok || !bytes.Equal(cmp.Data, want) {
			t.Errorf("%s: interface match = %#v, want data %q", r.UserData, r.Exprs[1], want)
		}
	}
}

func TestParsePort(t *testing.T) {
	tests := []struct {
		name     string
		expected spec.PortMapping
		input    string
		wantErr  bool
	}{
		{
			name: "map same ports host -> container",
			expected: spec.PortMapping{
				ContainerPort: 8443,
				HostPort:      8443,
			},
			input:   "8443:8443",
			wantErr: false,
		},
		{
			name: "map different ports host -> container",
			expected: spec.PortMapping{
				ContainerPort: 8080,
				HostPort:      8443,
			},
			input:   "8443:8080",
			wantErr: false,
		},
		{
			name: "map invalid container port",
			expected: spec.PortMapping{
				ContainerPort: 0,
				HostPort:      0,
			},
			input:   "8443:80808",
			wantErr: true,
		},
		{
			name: "map invalid container port",
			expected: spec.PortMapping{
				ContainerPort: 0,
				HostPort:      0,
			},
			input:   "8443:0",
			wantErr: true,
		},
		{
			name: "map invalid host port",
			expected: spec.PortMapping{
				ContainerPort: 0,
				HostPort:      0,
			},
			input:   "84438:8080",
			wantErr: true,
		},
		{
			name: "map invalid host port",
			expected: spec.PortMapping{
				ContainerPort: 0,
				HostPort:      0,
			},
			input:   "0:8080",
			wantErr: true,
		},
		{
			name: "too many ports",
			expected: spec.PortMapping{
				ContainerPort: 0,
				HostPort:      0,
			},
			input:   "8443:8080:8888",
			wantErr: true,
		},
		{
			name: "too few ports",
			expected: spec.PortMapping{
				ContainerPort: 0,
				HostPort:      0,
			},
			input:   "8443",
			wantErr: true,
		},
		{
			name: "negative port numbers",
			expected: spec.PortMapping{
				ContainerPort: 0,
				HostPort:      0,
			},
			input:   "-8443:8080",
			wantErr: true,
		},
		{
			name: "alphanumerical ports",
			expected: spec.PortMapping{
				ContainerPort: 0,
				HostPort:      0,
			},
			input:   "hello:world",
			wantErr: true,
		},
		{
			name: "port number too high",
			expected: spec.PortMapping{
				ContainerPort: 0,
				HostPort:      0,
			},
			input:   "67000:8080",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsePorts(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got.ContainerPort != tt.expected.ContainerPort || got.HostPort != tt.expected.HostPort {
				t.Fatalf("got %v, want %v", got, tt.expected)
			}
		})
	}
}
