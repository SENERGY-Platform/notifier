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
	"net"
	"net/url"
	"strings"
	"testing"

	"github.com/SENERGY-Platform/notifier/pkg/log"
	paho "github.com/eclipse/paho.mqtt.golang"
)

func TestRejectInternal(t *testing.T) {
	internal := []string{
		"10.43.0.10:1883",
		"172.16.0.1:1883",
		"172.31.255.255:1883",
		"192.168.1.1:1883",
		"127.0.0.1:1883",
		"0.0.0.0:1883",
		"169.254.169.254:80",
		"100.64.0.1:1883",
		"224.0.0.1:1883",
		"[::1]:1883",
		"[::]:1883",
		"[fd00::1]:1883",
		"[fe80::1%eth0]:1883",
		"[::ffff:10.0.0.1]:1883",
		"[64:ff9b::a00:1]:1883",
		"[::a00:1]:1883",
		"[2001:0:a00:1::1]:1883",
		"[2002:a00:1::1]:1883",
	}
	for _, address := range internal {
		if err := rejectInternal("tcp", address, nil); err == nil {
			t.Errorf("%v: expected rejection", address)
		}
	}
	external := []string{
		"8.8.8.8:1883",
		"172.32.0.1:1883",
		"139.18.44.10:8883",
		"[2001:4860:4860::8888]:1883",
	}
	for _, address := range external {
		if err := rejectInternal("tcp", address, nil); err != nil {
			t.Errorf("%v: unexpected rejection: %v", address, err)
		}
	}
}

// A name is checked by the address it resolves to when the connection is made.
func TestOpenExternalConnectionResolvesBeforeCheck(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())

	for _, broker := range []string{"tcp://localhost:" + port, "mqtt://127.0.0.1:" + port, "ssl://localhost:" + port} {
		uri, err := url.Parse(broker)
		if err != nil {
			t.Fatal(err)
		}
		conn, err := openExternalConnection(uri, *paho.NewClientOptions())
		if err == nil {
			conn.Close()
			t.Errorf("%v: expected rejection", broker)
		} else if !strings.Contains(err.Error(), "is internal") {
			t.Errorf("%v: unexpected error: %v", broker, err)
		}
	}
}

func TestOpenExternalConnectionRejectsUncheckedSchemes(t *testing.T) {
	for _, broker := range []string{"ws://example.com:80/mqtt", "wss://example.com:443/mqtt", "unix:///var/run/mqtt.sock"} {
		uri, err := url.Parse(broker)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := openExternalConnection(uri, *paho.NewClientOptions()); err == nil || !strings.Contains(err.Error(), "not supported") {
			t.Errorf("%v: expected unsupported scheme, got %v", broker, err)
		}
	}
}

// The publisher a user configures must not reach an internal broker.
func TestExternalPublisherRejectsInternalBroker(t *testing.T) {
	log.InitForTest()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan struct{}, 1)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			accepted <- struct{}{}
			conn.Close()
		}
	}()

	_, err = NewExternalPublisher(t.Context(), listener.Addr().String(), "", "", "test", 0)
	if err == nil || !strings.Contains(err.Error(), "is internal") {
		t.Fatalf("expected rejection, got %v", err)
	}
	select {
	case <-accepted:
		t.Fatal("external publisher connected to an internal address")
	default:
	}
}
