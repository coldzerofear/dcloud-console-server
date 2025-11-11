package main

import (
	"crypto/tls"
	"flag"
	"log"
	"net/http"
	"path"

	"github.com/emicklei/go-restful/v3"
	"k8s.io/client-go/rest"
	v1 "kubevirt.io/api/core/v1"
	"kubevirt.io/client-go/kubecli"
	"tydic.io/dcloud-console-server/pkg/console"
	"tydic.io/dcloud-console-server/pkg/console/authConfig"
	"tydic.io/dcloud-console-server/pkg/console/dialer"
	"tydic.io/dcloud-console-server/pkg/console/service"
)

var (
	disableCheckToken bool
	urlPathPrefix     = "/apis/subresources.kubevirt.io/v1/namespaces/{namespace:[a-z0-9][a-z0-9\\-]*}/virtualmachineinstances/{name:[a-z0-9][a-z0-9\\-]*}"
)

func init() {
	flag.BoolVar(&disableCheckToken, "disable-check-token", false, "disable check token will not validate the validity of socket sub protocol tokens in the proxy console (default: false)")
}

func main() {
	kubecli.Init()
	flag.Parse()
	kubecli.RegisterRestConfigHook(func(config *rest.Config) {
		config.GroupVersion = &v1.GroupVersion
	})
	cli, err := kubecli.GetKubevirtClient()
	if err != nil {
		log.Fatal(err)
	}
	certConfigReader, err := authConfig.NewVirtHandlerCertReader(cli)
	if err != nil {
		log.Fatal(err)
	}
	defer certConfigReader.Stop()

	createService := func(_ authConfig.Reader, _ bool) (*restful.WebService, error) {

		ws := new(restful.WebService)
		socketService := service.NewWebSocketService(disableCheckToken, cli, dialer.NewDialer(), certConfigReader)
		routeFunc := func(request *restful.Request, response *restful.Response) {
			subPath := path.Join("/static", request.PathParameter("staticPath"))
			http.ServeFile(response.ResponseWriter, request.Request, subPath)
		}
		ws.Route(ws.GET("/{staticPath:*}").
			To(routeFunc).Operation("getConsoleStaticPage").
			Notes("Return to the front-end static page").
			Doc("Get the static page of the console front-end"))

		ws.Route(ws.GET(urlPathPrefix + "/vnc").
			To(socketService.VNCHandler).
			Doc("Proxy access to VNC").
			Operation("vncProxy").
			Param(ws.PathParameter("namespace", "The namespace of the virtual machine instance").DataType("string").Required(true)).
			Param(ws.PathParameter("name", "The name of the virtual machine instance").DataType("string").Required(true)))

		ws.Route(ws.GET(urlPathPrefix + "/console").
			To(socketService.ConsoleHandler).
			Doc("Proxy access to serial console").
			Operation("consoleProxy").
			Param(ws.PathParameter("namespace", "The namespace of the virtual machine instance").DataType("string").Required(true)).
			Param(ws.PathParameter("name", "The name of the virtual machine instance").DataType("string").Required(true)))

		return ws, nil
	}

	if err = console.Run(cli, createService, func(config *tls.Config) {
		config.ClientAuth = tls.NoClientCert
	}); err != nil {
		log.Fatal(err)
	}
}
