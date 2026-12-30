//go:build linux

package network

import (
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"

	"ctrz/spec"

	"github.com/google/nftables"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
	"github.com/vishvananda/netlink"
)

type nftController interface {
	AddRule(r *nftables.Rule) *nftables.Rule
	DelRule(r *nftables.Rule) error
	GetRules(t *nftables.Table, c *nftables.Chain) ([]*nftables.Rule, error)
	ListChains() ([]*nftables.Chain, error)
	AddChain(c *nftables.Chain) *nftables.Chain
	AddTable(t *nftables.Table) *nftables.Table
	DelTable(t *nftables.Table)
	Flush() error
}

var _ nftController = (*nftables.Conn)(nil)

func (m Manager) SetupHostNetworking() error {
	if out, err := exec.Command(
		"sysctl",
		"-w",
		"net.ipv6.conf.all.forwarding=1",
	).CombinedOutput(); err != nil {
		return fmt.Errorf("enable ipv6_forwarding failed: %v: %s", err, out)
	}
	if out, err := exec.Command(
		"sysctl",
		"-w",
		"net.ipv4.ip_forward=1",
	).CombinedOutput(); err != nil {
		return fmt.Errorf("enable ip_forward failed: %v: %s", err, out)
	}
	//TODO: review this one (CVE-2020-8558)
	if out, err := exec.Command(
		"sysctl",
		"-w",
		"net.ipv4.conf.all.route_localnet=1",
	).CombinedOutput(); err != nil {
		return fmt.Errorf("enable ip_forward failed: %v: %s", err, out)
	}

	_, err := ensureBridge(m.Bridge, m.Gateway)
	if err != nil {
		return fmt.Errorf("Error ensuring bridge: %v\n", err)
	}

	if err := m.masquerade(); err != nil {
		return fmt.Errorf("Error establishing NAT rules: %v\n", err)
	}

	if err := m.outboundForward(); err != nil {
		return fmt.Errorf("Error establishing oubound rule: %v\n", err)
	}

	if err := m.allowReturnTraffic(); err != nil {
		return fmt.Errorf("Error allowing return traffic: %v\n", err)
	}

	return nil
}

func parsePorts(ports string) (spec.PortMapping, error) {
	parts := strings.Split(ports, ":")
	if len(parts) != 2 {
		return spec.PortMapping{}, fmt.Errorf("invalid port mapping: %s", ports)
	}
	hp, err := strconv.Atoi(parts[0])
	if err != nil {
		return spec.PortMapping{}, fmt.Errorf("Invalid host port: %s: %v", parts[0], err)
	}
	cp, err := strconv.Atoi(parts[1])
	if err != nil {
		return spec.PortMapping{}, fmt.Errorf("Invalid container port: %s: %v", parts[1], err)
	}
	if cp < 1 || hp < 1 || cp > 65535 || hp > 65535 {
		return spec.PortMapping{}, fmt.Errorf("invalid port mapping: %s", ports)
	}
	return spec.PortMapping{HostPort: hp, ContainerPort: cp}, nil
}

func ensureBridge(name, gateway string) (netlink.Link, error) {
	link, err := netlink.LinkByName(name)
	if err != nil {
		attrs := netlink.NewLinkAttrs()
		attrs.Name = name

		link = &netlink.Bridge{
			LinkAttrs: attrs,
		}

		if err := netlink.LinkAdd(link); err != nil {
			return nil, fmt.Errorf("create bridge %s: %v", name, err)
		}
	}

	if link.Type() != "bridge" {
		return nil, fmt.Errorf("%s exists but is not a bridge", name)
	}
	addr, err := netlink.ParseAddr(gateway)
	if err != nil {
		return nil, fmt.Errorf("parse bridge subnet %s: %v", gateway, err)
	}
	if err := netlink.AddrReplace(link, addr); err != nil {
		return nil, fmt.Errorf("configure bridge %s address %s: %v", name, gateway, err)
	}
	if err := netlink.LinkSetUp(link); err != nil {
		return nil, fmt.Errorf("bring bridge %s up: %v", name, err)
	}

	return link, nil
}

func (m Manager) masquerade() error {
	c := m.Nftables.Conn
	table := m.Nftables.Table

	_, subnet, err := net.ParseCIDR(m.Subnet)
	if err != nil {
		return fmt.Errorf("Error parsing subnet %s: %v\n", m.Subnet, err)
	}

	subnetIP := subnet.IP.To4()
	if subnetIP == nil {
		return fmt.Errorf("Subnet %s is not IPv4\n", m.Subnet)
	}

	ones, bits := subnet.Mask.Size()
	if bits != 32 || ones != 24 {
		return fmt.Errorf("Subnet %s must be an IPv4 /24", m.Subnet)
	}

	outbound := m.getOutboundRule(subnetIP)
	inbound := m.getInboundRule(subnetIP)

	return ensureRules(c, table, m.Nftables.Postruting, outbound, inbound)
}

func (m Manager) getOutboundRule(subnet net.IP) *nftables.Rule {
	table := m.Nftables.Table
	ruleID := fmt.Sprintf("ctrz:nat:%s", m.Subnet)

	// iptables -t nat -A POSTROUTING -s 10.200.1.0/24 -j MASQUERADE
	return &nftables.Rule{
		Table:    table,
		Chain:    m.Nftables.Postruting,
		UserData: []byte(ruleID),
		Exprs: []expr.Any{
			&expr.Payload{
				DestRegister: reg1,
				Base:         expr.PayloadBaseNetworkHeader,
				Len:          3,
				Offset:       12,
			},
			&expr.Cmp{
				Op:       expr.CmpOpEq,
				Register: reg1,
				Data:     subnet[:3],
			},
			&expr.Masq{},
		},
	}
}

func (m Manager) getInboundRule(subnet net.IP) *nftables.Rule {
	table := m.Nftables.Table
	ruleID := fmt.Sprintf("ctrz:nat:127.0.0.0/8:%s", m.Subnet)

	// iptables -t nat -A POSTROUTING -s 127.0.0.0/8 -d 10.200.1.0/24 -j MASQUERADE
	return &nftables.Rule{
		Table:    table,
		Chain:    m.Nftables.Postruting,
		UserData: []byte(ruleID),
		Exprs: []expr.Any{
			&expr.Payload{
				DestRegister: reg1,
				Base:         expr.PayloadBaseNetworkHeader,
				Len:          1,
				Offset:       12,
			},
			&expr.Cmp{
				Op:       expr.CmpOpEq,
				Register: reg1,
				Data:     []byte{127},
			},
			&expr.Payload{
				DestRegister: reg1,
				Base:         expr.PayloadBaseNetworkHeader,
				Len:          3,
				Offset:       16,
			},
			&expr.Cmp{
				Op:       expr.CmpOpEq,
				Register: reg1,
				Data:     subnet[:3],
			},
			&expr.Masq{},
		},
	}
}

func ensureRules(c nftController, t *nftables.Table, ch *nftables.Chain, want ...*nftables.Rule) error {
	have, err := c.GetRules(t, ch)
	if err != nil {
		return fmt.Errorf("list rules: %w", err)
	}
	exists := make(map[string]bool, len(have))
	for _, r := range have {
		exists[string(r.UserData)] = true
	}
	added := false
	for _, r := range want {
		if !exists[string(r.UserData)] {
			c.AddRule(r)
			added = true
		}
	}
	if !added {
		return nil
	}
	return c.Flush()
}

func (m Manager) outboundForward() error {
	c := m.Nftables.Conn
	table := m.Nftables.Table
	ruleId := fmt.Sprintf("ctrz:forward:%s", m.Bridge)

	// iptables -A FORWARD -i ctrz-br0 -j ACCEPT
	// add rule ip ctrz forward iifname "ctrz-br0" accept
	rule := &nftables.Rule{
		Table:    table,
		Chain:    m.Nftables.Forward,
		UserData: []byte(ruleId),
		Exprs: []expr.Any{
			&expr.Meta{
				Key:      expr.MetaKeyIIFNAME,
				Register: reg1,
			},
			&expr.Cmp{
				Op:       expr.CmpOpEq,
				Register: reg1,
				Data:     ifname(m.Bridge),
			},
			&expr.Verdict{
				Kind: expr.VerdictAccept,
			},
		},
	}

	return ensureRules(c, table, m.Nftables.Forward, rule)
}

func (m Manager) allowReturnTraffic() error {
	/*
		iptables -A FORWARD -o ctrz-br0 -m conntrack --cstate ESTABLISHED,RELATED -j ACCEPT
		sudo nft --debug=netlink add rule ip ctrz forward oifname "ctrz-br0" ct state established,related accept

		  [ meta load oifname => reg 1 ]
		  [ cmp eq reg 1 0x7a727463 0x3072622d 0x00000000 0x00000000 ]
		  [ ct load state => reg 1 ]
		  [ bitwise reg 1 = ( reg 1 & 0x00000006 ) ^ 0x00000000 ]
		  [ cmp neq reg 1 0x00000000 ]
		  [ immediate reg 0 accept ]

	*/
	c := m.Nftables.Conn
	table := m.Nftables.Table
	ruleId := fmt.Sprintf("ctrz:return:%s", m.Bridge)

	rule := &nftables.Rule{
		Table:    table,
		Chain:    m.Nftables.Forward,
		UserData: []byte(ruleId),
		Exprs: []expr.Any{
			&expr.Meta{
				Key:      expr.MetaKeyOIFNAME,
				Register: reg1,
			},
			&expr.Cmp{
				Op:       expr.CmpOpEq,
				Register: reg1,
				Data:     ifname(m.Bridge),
			},
			&expr.Ct{
				Key:      expr.CtKeySTATE,
				Register: reg1,
			},
			&expr.Bitwise{
				SourceRegister: reg1,
				DestRegister:   reg1,
				Len:            4,
				Mask:           binaryutil.NativeEndian.PutUint32(expr.CtStateBitESTABLISHED | expr.CtStateBitRELATED),
				Xor:            []byte{0, 0, 0, 0},
			},
			&expr.Cmp{
				Op:       expr.CmpOpNeq,
				Register: reg1,
				Data:     []byte{0, 0, 0, 0},
			},
			&expr.Verdict{
				Kind: expr.VerdictAccept,
			},
		},
	}

	return ensureRules(c, table, m.Nftables.Forward, rule)
}

func ifname(name string) []byte {
	b := make([]byte, 16)
	copy(b, name)
	return b
}
