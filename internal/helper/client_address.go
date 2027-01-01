package helper

import "net/netip"

// ClientNetwork names the client behind an address for a limit. An IPv6 client owns
// at least a /64 network and can use another address of it for each request, so all
// addresses of the network count as one client.
func ClientNetwork(ip string) string {
	address, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	address = address.Unmap()
	if address.Is4() {
		return address.String()
	}
	return netip.PrefixFrom(address.WithZone(""), 64).Masked().String()
}
