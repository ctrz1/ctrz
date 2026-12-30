//go:build linux

package network

/**
import (
	"ctrz/spec"
	"testing"

	"github.com/google/nftables"
)

type fakeController struct {
	calls []string

	delRuleErr    error
	getRulesErr   error
	listChainsErr error
	flushErr      error

	gotRules []*nftables.Rule
	chains   []*nftables.Chain
}

/**
	AddRule(r *nftables.Rule) *nftables.Rule
	DelRule(r *nftables.Rule) error
	GetRules(t *nftables.Table, c *nftables.Chain) ([]*nftables.Rule, error)
	ListChains() ([]*nftables.Chain, error)
	AddChain(c *nftables.Chain) *nftables.Chain
	AddTable(t *nftables.Table) *nftables.Table
	DelTable(t *nftables.Table)
	Flush() error
* * /

func (f *fakeController) AddRule(r *nftables.Rule) *nftables.Rule {
	f.calls = append(f.calls, "AddRule: " + r.Chain.Name)
	f.gotRules = append(f.gotRules, r)
	return r
}

func (f *fakeController) DelRule(r *nftables.Rule) (error) {
	f.calls = append(f.calls, "DelRule: " + r.Chain.Name)
	return f.delRuleErr
}

func (f *fakeController) GetRules(t *nftables.Table, c *nftables.Chain) ([]*nftables.Rule, error) {
	f.calls = append(f.calls, "ListChains")
	return f.gotRules, f.getRulesErr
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
	f.calls = append(f.calls, "AddTable: "+t.Name)
	return t
}

func (f *fakeController) DelTable(t *nftables.Table) *nftables.Table {
	f.calls = append(f.calls, "DelTable: "+t.Name)
	return t
}

func (f *fakeController) Flush() error {
	f.calls = append(f.calls, "Flush")
	return f.flushErr
}

func TestMasquerade(t *testing.T) {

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
			if err != nil && tt.wantErr == false {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.ContainerPort != tt.expected.ContainerPort || got.HostPort != tt.expected.HostPort {
				t.Fatalf("got %v, want %v", got, tt.expected)
			}
		})
	}
}
**/
