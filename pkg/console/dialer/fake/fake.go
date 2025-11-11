package fake

import (
	"crypto/tls"
	"net"
	"net/http"

	v1 "kubevirt.io/api/core/v1"
	"kubevirt.io/client-go/kubecli"
	api "tydic.io/dcloud-console-server/api/v1"
	"tydic.io/dcloud-console-server/pkg/console/dialer"
)

type fakeDialer struct {
	DialVirtHandlerFunc func(kubevirtClient kubecli.KubevirtClient, vmi *v1.VirtualMachineInstance, tlsConfig *tls.Config, accessType api.AccessType) (net.Conn, error)
	UpgradeFunc         func(responseWriter http.ResponseWriter, request *http.Request) (net.Conn, error)
}

var _ dialer.Dialer = &fakeDialer{}

func (f *fakeDialer) DialVirtHandler(kubevirtClient kubecli.KubevirtClient, vmi *v1.VirtualMachineInstance, tlsConfig *tls.Config, accessType api.AccessType) (net.Conn, error) {
	return f.DialVirtHandlerFunc(kubevirtClient, vmi, tlsConfig, accessType)
}

func (f *fakeDialer) Upgrade(responseWriter http.ResponseWriter, request *http.Request) (net.Conn, error) {
	return f.UpgradeFunc(responseWriter, request)
}
