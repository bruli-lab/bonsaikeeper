package objectstorage

import (
	"fmt"
	"net"
	"net/netip"
	"syscall"
)

// blockInternal rejects a connection to a loopback, link-local or unspecified
// address, so a user-supplied backup endpoint cannot reach the cloud metadata
// service (169.254.169.254) or a service bound to localhost. Private LAN ranges
// stay allowed, because a user may keep their own S3 at home. It runs on the
// address already resolved for each attempt, so a hostname that resolves to a
// blocked address is blocked too.
func blockInternal(_, address string, _ syscall.RawConn) error {
	return BlockedAddress(address)
}

func BlockedAddress(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("backup storage address %q is not allowed", address)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("backup storage address %q is not allowed", address)
	}
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return fmt.Errorf("backup storage address %s is not allowed", ip)
	}
	return nil
}
