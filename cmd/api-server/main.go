package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"

	"github.com/emicklei/go-restful/v3"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	v1 "kubevirt.io/api/core/v1"
	"kubevirt.io/client-go/kubecli"
	api "tydic.io/dcloud-console-server/api/v1"
	"tydic.io/dcloud-console-server/pkg/console"
	"tydic.io/dcloud-console-server/pkg/console/authConfig"
	"tydic.io/dcloud-console-server/pkg/console/service"
)

var (
	groupVersion = metav1.GroupVersionForDiscovery{
		GroupVersion: api.Group + "/" + api.Version,
		Version:      api.Version,
	}
	apiGroup = metav1.APIGroup{
		TypeMeta: metav1.TypeMeta{
			Kind:       "APIGroup",
			APIVersion: "v1",
		},
		Name:             api.Group,
		Versions:         []metav1.GroupVersionForDiscovery{groupVersion},
		PreferredVersion: groupVersion,
	}
	apiGroupList = metav1.APIGroupList{
		TypeMeta: metav1.TypeMeta{
			Kind:       "APIGroupList",
			APIVersion: "v1",
		},
		Groups: []metav1.APIGroup{apiGroup},
	}
)

func webService(handlers service.Service) *restful.WebService {
	ws := new(restful.WebService)
	ws.Route(ws.GET("/apis/" + groupVersion.GroupVersion + "/namespaces/{namespace:[a-z0-9][a-z0-9\\-]*}/virtualmachines/{name:[a-z0-9][a-z0-9\\-]*}/vnc").
		To(handlers.VNCTokenHandler).
		Doc("Generate VNC Token").
		Operation("vncToken").
		Notes("Generate a VNC token for a virtual machine instance").
		Param(ws.PathParameter("namespace", "The namespace of the virtual machine").DataType("string").Required(true)).
		Param(ws.PathParameter("name", "The name of the virtual machine").DataType("string").Required(true)).
		Param(ws.QueryParameter("duration", "The duration of the token")))

	ws.Route(ws.GET("/apis/" + groupVersion.GroupVersion + "/namespaces/{namespace:[a-z0-9][a-z0-9\\-]*}/virtualmachines/{name:[a-z0-9][a-z0-9\\-]*}/console").
		To(handlers.ConsoleTokenHandler).
		Doc("Generate Serial Console Token").
		Operation("serialConsoleToken").
		Notes("Generate a Serial Console token for a virtual machine instance").
		Param(ws.PathParameter("namespace", "The namespace of the virtual machine").DataType("string").Required(true)).
		Param(ws.PathParameter("name", "The name of the virtual machine").DataType("string").Required(true)).
		Param(ws.QueryParameter("duration", "The duration of the token")))

	// This endpoint is called by the API Server to get available resources.
	// 由k8s api-server调用得知当前server提供的服务
	ws.Route(ws.GET("/apis/"+groupVersion.GroupVersion).
		Produces(restful.MIME_JSON).Writes(metav1.APIResourceList{}).
		To(func(request *restful.Request, response *restful.Response) {
			list := &metav1.APIResourceList{
				TypeMeta: metav1.TypeMeta{
					Kind:       "APIResourceList",
					APIVersion: "v1",
				},
				GroupVersion: groupVersion.GroupVersion,
				APIResources: []metav1.APIResource{
					{
						Name:       "virtualmachines/vnc",
						Namespaced: true,
					},
					{
						Name:       "virtualmachines/console",
						Namespaced: true,
					},
				},
			}
			response.WriteAsJson(list)
		}).
		Operation("getAPIResources").
		Doc("Get the list of API resources").
		Notes("Returns a list of available API resources").
		Returns(http.StatusOK, "OK", metav1.APIResourceList{}).
		Returns(http.StatusNotFound, "NotFound", ""))

	// K8s needs the ability to query info about a specific API group
	// 由k8s api-server调用得知当前的组信息
	ws.Route(ws.GET("/apis/"+api.Group).
		Produces(restful.MIME_JSON).Writes(metav1.APIGroup{}).
		To(func(request *restful.Request, response *restful.Response) {
			response.WriteAsJson(apiGroup)
		}).
		Operation("getAPIGroup").
		Doc("Get the API Group information").
		Notes("Returns information about the API group").
		Returns(http.StatusOK, "OK", metav1.APIGroup{}).
		Returns(http.StatusNotFound, "NotFound", ""))

	// K8s needs the ability to query the list of API groups this endpoint supports
	// 由k8s api-server调用得知当前服务提供的组列表
	ws.Route(ws.GET("apis").
		Produces(restful.MIME_JSON).Writes(metav1.APIGroupList{}).
		To(func(request *restful.Request, response *restful.Response) {
			response.WriteAsJson(apiGroupList)
		}).
		Operation("getAPIGroupList").
		Doc("Get the list of API Groups").
		Notes("Returns a list of available API groups").
		Returns(http.StatusOK, "OK", metav1.APIGroupList{}).
		Returns(http.StatusNotFound, "NotFound", ""))

	// K8s needs the ability to query the root paths
	ws.Route(ws.GET("/").
		Produces(restful.MIME_JSON).Writes(metav1.RootPaths{}).
		To(func(request *restful.Request, response *restful.Response) {
			response.WriteAsJson(&metav1.RootPaths{
				Paths: []string{
					"/apis",
					"/apis/" + api.Group,
					"/apis/" + api.Group + "/" + api.Version,
				},
			})
		}).
		Operation("getRootPaths").
		Doc("Get the root paths").
		Notes("Returns the root paths for the API server").
		Returns(http.StatusOK, "OK", metav1.RootPaths{}))

	return ws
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
	createService := func(reader authConfig.Reader, disableTLS bool) (*restful.WebService, error) {
		if disableTLS {
			return nil, fmt.Errorf("apiserver cannot support disabling TLS verification")
		}
		handlers := service.NewService(cli, reader)
		return webService(handlers), nil
	}
	if err = console.Run(cli, createService, nil); err != nil {
		log.Fatal(err)
	}
}
