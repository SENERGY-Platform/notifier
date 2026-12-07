/*
 * Copyright 2026 InfAI (CC SES)
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *    http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package mqtt

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"syscall"

	paho "github.com/eclipse/paho.mqtt.golang"
)

// Address ranges that are not reachable from the internet, besides those netip
// classifies: reserved IPv4 space and IPv6 forms that embed an IPv4 address
// (IPv4-compatible, NAT64, Teredo, 6to4). The cluster's own public addresses
// are left to the NetworkPolicy.
var internalPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2002::/16"),
}

func isInternal(addr netip.Addr) bool {
	addr = addr.Unmap()
	if addr.IsUnspecified() || addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsMulticast() {
		return true
	}
	for _, prefix := range internalPrefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// rejectInternal runs after DNS resolution, once per address the dialer tries,
// so a name that resolves to a different address at connect time than at
// save time is still checked.
func rejectInternal(_ string, address string, _ syscall.RawConn) error {
	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("broker address %q: %w", address, err)
	}
	if isInternal(addrPort.Addr()) {
		return fmt.Errorf("broker address %v is internal", addrPort.Addr())
	}
	return nil
}

// openExternalConnection replaces paho's connection setup for brokers that users
// configure. It refuses internal addresses and the schemes whose dial cannot be
// checked: paho opens websockets with its own dialer and unix sockets are local.
func openExternalConnection(uri *url.URL, options paho.ClientOptions) (net.Conn, error) {
	dialer := net.Dialer{}
	if options.Dialer != nil {
		dialer = *options.Dialer
	}
	dialer.Control = rejectInternal
	switch uri.Scheme {
	case "mqtt", "tcp":
		return dialer.Dial("tcp", uri.Host)
	case "ssl", "tls", "mqtts", "mqtt+ssl", "tcps":
		return tls.DialWithDialer(&dialer, "tcp", uri.Host, options.TLSConfig)
	default:
		return nil, fmt.Errorf("broker scheme %q is not supported", uri.Scheme)
	}
}
