//go:build linux

package network

import (
	"fmt"
	"net"
	"strings"

	"github.com/vishvananda/netlink"
)

func (m Manager) SetupNetns(containerIP string, exposePorts bool) error {
	lo, err := netlink.LinkByName("lo")
	if err != nil {
		return fmt.Errorf("Error finding loopback: %v\n", err)
	}

	if err := netlink.LinkSetUp(lo); err != nil {
		return fmt.Errorf("Error bringing loopback up: %v\n", err)
	}

	if !exposePorts {
		return nil
	}

	link, err := netlink.LinkByName(m.ContainerInterface)
	if err != nil {
		return fmt.Errorf("Error finding %s: %v\n", m.ContainerInterface, err)
	}

	ip := net.ParseIP(containerIP)
	if ip == nil {
		return fmt.Errorf("Invalid container IP %s\n", containerIP)
	}

	addr := &netlink.Addr{
		IPNet: &net.IPNet{
			IP:   ip,
			Mask: net.CIDRMask(24, 32),
		},
	}

	if err := netlink.AddrAdd(link, addr); err != nil {
		return fmt.Errorf("Error assigning container IP: %v\n", err)
	}

	if err := netlink.LinkSetUp(link); err != nil {
		return fmt.Errorf("Error bringing container interface up: %v\n", err)
	}

	gateway := net.ParseIP(strings.Split(m.Gateway, "/")[0])
	if gateway == nil {
		return fmt.Errorf("Invalid gateway %s\n", m.Gateway)
	}

	route := &netlink.Route{
		LinkIndex: link.Attrs().Index,
		Gw:        gateway,
	}

	if err := netlink.RouteAdd(route); err != nil {
		return fmt.Errorf("Error adding default route: %v\n", err)
	}

	return nil
}
