package dialer

import (
	"crypto/tls"
	"net"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	v1 "kubevirt.io/api/core/v1"
	. "kubevirt.io/client-go/generated/kubevirt/clientset/versioned/typed/core/v1"
	"kubevirt.io/client-go/kubecli"
	"kubevirt.io/client-go/log"
	"kubevirt.io/client-go/subresources"
	api "tydic.io/dcloud-console-server/api/v1"
)

type Dialer interface {
	DialVirtHandler(kubevirtClient kubecli.KubevirtClient, vmi *v1.VirtualMachineInstance, tlsConfig *tls.Config, accessType api.AccessType) (net.Conn, error)
	Upgrade(responseWriter http.ResponseWriter, request *http.Request) (net.Conn, error)
}

func NewDialer() Dialer {
	return &dialer{}
}

type dialer struct{}

// 直连控制vmi的virt-handler pod
// 需要pod list权限
func (d *dialer) DialVirtHandler(kubevirtClient kubecli.KubevirtClient, vmi *v1.VirtualMachineInstance, tlsConfig *tls.Config, accessType api.AccessType) (net.Conn, error) {
	var (
		uri             string
		err             error
		virtHandlerConn = kubecli.NewVirtHandlerClient(kubevirtClient, http.DefaultClient).
				Port(8186).Namespace("kubevirt").ForNode(vmi.Status.NodeName)
	)
	switch accessType {
	case api.CONSOLE:
		uri, err = virtHandlerConn.ConsoleURI(vmi)
	case api.VNC:
		uri, err = virtHandlerConn.VNCURI(vmi)
	}
	if err != nil {
		return nil, err
	}
	log.Log.Infof("websocket url: %s", uri)
	dialer := &websocket.Dialer{
		WriteBufferSize: WebsocketMessageBufferSize,
		ReadBufferSize:  WebsocketMessageBufferSize,
		Subprotocols:    []string{subresources.PlainStreamProtocolName},
		TLSClientConfig: tlsConfig,
	}
	result, _, err := dialer.Dial(uri, nil)
	if err != nil {
		return nil, err
	}
	return result.UnderlyingConn(), nil
}

func (d *dialer) Upgrade(w http.ResponseWriter, r *http.Request) (net.Conn, error) {
	upgrader := NewUpgrader()
	subProtocols := websocket.Subprotocols(r)
	if len(subProtocols) > 0 {
		upgrader.Subprotocols = append(upgrader.Subprotocols, subProtocols...)
	}
	upgrader.HandshakeTimeout = 10 * time.Second
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil, err
	}
	return conn.UnderlyingConn(), nil
}
