package service

import (
	"net/http"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
)

func TestNewRelayTransportUsesSafeConnectionTimeouts(t *testing.T) {
	origRelayTimeout := common.RelayTimeout
	origMaxIdleConns := common.RelayMaxIdleConns
	origMaxIdleConnsPerHost := common.RelayMaxIdleConnsPerHost
	t.Cleanup(func() {
		common.RelayTimeout = origRelayTimeout
		common.RelayMaxIdleConns = origMaxIdleConns
		common.RelayMaxIdleConnsPerHost = origMaxIdleConnsPerHost
	})

	common.RelayTimeout = 0
	common.RelayMaxIdleConns = 123
	common.RelayMaxIdleConnsPerHost = 45

	transport := newRelayTransport(http.ProxyFromEnvironment)

	if transport.DialContext == nil {
		t.Fatalf("expected DialContext to be configured")
	}
	if transport.TLSHandshakeTimeout != defaultUpstreamTLSHandshakeTimeout {
		t.Fatalf("expected TLSHandshakeTimeout %v, got %v", defaultUpstreamTLSHandshakeTimeout, transport.TLSHandshakeTimeout)
	}
	if transport.IdleConnTimeout != defaultUpstreamIdleConnTimeout {
		t.Fatalf("expected IdleConnTimeout %v, got %v", defaultUpstreamIdleConnTimeout, transport.IdleConnTimeout)
	}
	if transport.ExpectContinueTimeout != defaultExpectContinueTimeout {
		t.Fatalf("expected ExpectContinueTimeout %v, got %v", defaultExpectContinueTimeout, transport.ExpectContinueTimeout)
	}
	if transport.MaxIdleConns != 123 {
		t.Fatalf("expected MaxIdleConns 123, got %d", transport.MaxIdleConns)
	}
	if transport.MaxIdleConnsPerHost != 45 {
		t.Fatalf("expected MaxIdleConnsPerHost 45, got %d", transport.MaxIdleConnsPerHost)
	}
}

func TestNewRelayTransportBoundsHandshakeTimeoutByRelayTimeout(t *testing.T) {
	origRelayTimeout := common.RelayTimeout
	t.Cleanup(func() {
		common.RelayTimeout = origRelayTimeout
	})

	common.RelayTimeout = 3
	transport := newRelayTransport(http.ProxyFromEnvironment)

	if want := 3 * time.Second; transport.TLSHandshakeTimeout != want {
		t.Fatalf("expected TLSHandshakeTimeout %v, got %v", want, transport.TLSHandshakeTimeout)
	}
}
