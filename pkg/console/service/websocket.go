package service

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/emicklei/go-restful/v3"
	"github.com/gorilla/websocket"
	authv1 "k8s.io/api/authentication/v1"
	authzv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"kubevirt.io/client-go/kubecli"
	"kubevirt.io/client-go/log"
	v1 "tydic.io/dcloud-console-server/api/v1"
	"tydic.io/dcloud-console-server/pkg/console/authConfig"
	"tydic.io/dcloud-console-server/pkg/console/dialer"
	"tydic.io/dcloud-console-server/pkg/console/tlsconfig"
)

type WebSocketService interface {
	VNCHandler(request *restful.Request, response *restful.Response)
	ConsoleHandler(request *restful.Request, response *restful.Response)
}

type webSocketService struct {
	disableCheckToken bool
	kubevirtClient    kubecli.KubevirtClient
	certConfig        authConfig.CertReader
	websocketDialer   dialer.Dialer
}

func NewWebSocketService(
	disableCheckToken bool,
	kubevirtClient kubecli.KubevirtClient,
	websocketDialer dialer.Dialer,
	certConfig authConfig.CertReader) WebSocketService {
	return &webSocketService{
		disableCheckToken: disableCheckToken,
		kubevirtClient:    kubevirtClient,
		certConfig:        certConfig,
		websocketDialer:   websocketDialer,
	}
}

func (s *webSocketService) VNCHandler(request *restful.Request, response *restful.Response) {
	s.proxyHandler(request, response, v1.VNC)
}

func (s *webSocketService) ConsoleHandler(request *restful.Request, response *restful.Response) {
	s.proxyHandler(request, response, v1.CONSOLE)
}

func getAuthTokenWebsocket(request *restful.Request) string {
	subprotocols := websocket.Subprotocols(request.Request)

	const authSubprotocolPrefix = "base64url.bearer.authorization.k8s.io."
	for _, subprotocol := range subprotocols {
		if strings.HasPrefix(subprotocol, authSubprotocolPrefix) {
			return subprotocol[len(authSubprotocolPrefix):]
		}
	}
	return ""
}

func (s *webSocketService) checkToken(request *restful.Request, authToken, vmiName, vmiNamespace string, accessType v1.AccessType) error {
	tokenReview := &authv1.TokenReview{
		Spec: authv1.TokenReviewSpec{
			Token: authToken,
		},
	}
	// 通过TokenReview得知token的用户信息
	tokenReview, err := s.kubevirtClient.AuthenticationV1().TokenReviews().
		Create(request.Request.Context(), tokenReview, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("error authenticating token: %s", err)
	}
	if tokenReview.Status.Error != "" {
		return fmt.Errorf("error authenticating token: %s", tokenReview.Status.Error)
	}
	if !tokenReview.Status.Authenticated {
		return fmt.Errorf("token is not authenticated")
	}
	extras := map[string]authzv1.ExtraValue{}
	for key, value := range tokenReview.Status.User.Extra {
		extras[key] = authzv1.ExtraValue(value)
	}
	// 检查用户是否有操作权限
	err = checkVmiAccessReview(s.kubevirtClient, request.Request.Context(), vmiName, vmiNamespace,
		tokenReview.Status.User.Username, tokenReview.Status.User.UID, tokenReview.Status.User.Groups, extras, accessType)
	if err != nil {
		return err
	}
	return nil
}

// 尝试多种不同的base64编码器以兼容更多的编码规范
func DecodeBase64Token(base64Token string) (string, error) {
	authTokenBytes, err := base64.RawURLEncoding.DecodeString(base64Token)
	if err != nil {
		authTokenBytes, err = base64.URLEncoding.DecodeString(base64Token)
	}
	if err != nil {
		authTokenBytes, err = base64.RawStdEncoding.DecodeString(base64Token)
	}
	if err != nil {
		authTokenBytes, err = base64.StdEncoding.DecodeString(base64Token)
	}
	if err != nil {
		return "", err
	}
	return string(authTokenBytes), nil
}

func (s *webSocketService) proxyHandler(request *restful.Request, response *restful.Response, accessType v1.AccessType) {
	namespace := request.PathParameter("namespace")
	name := request.PathParameter("name")
	if namespace == "" || name == "" {
		_ = response.WriteError(http.StatusBadRequest, fmt.Errorf("namespace and name parameters are required"))
		return
	}

	log.Log.Infof("vmi %s/%s proxy handler %s ", namespace, name, string(accessType))

	if !s.disableCheckToken {
		authToken := getAuthTokenWebsocket(request)
		if len(authToken) == 0 {
			log.Log.Errorf("get auth token subprotocol failed: %v", websocket.Subprotocols(request.Request))
			_ = response.WriteErrorString(http.StatusUnauthorized, "request is not authenticated")
			return
		}
		authToken, err := DecodeBase64Token(authToken)
		if err != nil {
			log.Log.Errorf("decode base64 token failed: %v", err)
			_ = response.WriteErrorString(http.StatusUnauthorized, fmt.Sprintf("failed to decode base64 token: %s", err))
			return
		}
		err = s.checkToken(request, authToken, name, namespace, accessType)
		if err != nil {
			log.Log.Errorf("check token failed: %v", err)
			_ = response.WriteError(http.StatusUnauthorized, err)
			return
		}
	}
	opt := metav1.GetOptions{ResourceVersion: "0"}
	vmi, err := s.kubevirtClient.VirtualMachineInstance(namespace).Get(request.Request.Context(), name, opt)
	if err != nil {
		log.Log.Errorf("get vmi %s/%s failed: %v", namespace, name, err)
		if errors.IsNotFound(err) {
			_ = response.WriteError(http.StatusNotFound, fmt.Errorf("VirtualMachineInstance does no exist: %w", err))
			return
		}
		_ = response.WriteError(http.StatusInternalServerError, fmt.Errorf("error getting VirtualMachineInstance: %w", err))
		return
	}

	if !vmi.IsRunning() {
		log.Log.Infof("vmi %s/%s is not running", vmi.Namespace, vmi.Name)
		_ = response.WriteError(http.StatusNotFound, fmt.Errorf("VMI %s/%s is not running", vmi.Namespace, vmi.Name))
		return
	}

	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		ClientAuth:         tls.RequireAndVerifyClientCert,
		GetClientCertificate: func(info *tls.CertificateRequestInfo) (*tls.Certificate, error) {
			certBytes, keyBytes, err := s.certConfig.GetCertAndKeyBytes()
			if err != nil {
				log.Log.Errorf("get virt-handler cert failed: %v", err)
				return nil, err
			}
			return tlsconfig.LoadCertificateBytes(certBytes, keyBytes)
		},
	}

	serverConn, err := s.websocketDialer.DialVirtHandler(s.kubevirtClient, vmi, tlsConfig, accessType)
	if err != nil {
		_ = response.WriteError(http.StatusInternalServerError, fmt.Errorf("failed dial %s: %w", accessType, err))
		return
	}

	clientConn, err := s.websocketDialer.Upgrade(response.ResponseWriter, request.Request)
	if err != nil {
		serverConn.Close()
		_ = response.WriteError(http.StatusInternalServerError, fmt.Errorf("failed upgrade client connection: %w", err))
		return
	}

	ctx, cancel := context.WithCancel(request.Request.Context())
	defer cancel()
	go func() {
		<-ctx.Done()
		serverConn.Close()
		clientConn.Close()
	}()

	copyResults := make(chan error, 2)
	go func() {
		_, err := io.Copy(clientConn, serverConn)
		copyResults <- err
	}()
	go func() {
		_, err := io.Copy(serverConn, clientConn)
		copyResults <- err
	}()

	res1 := <-copyResults
	cancel()
	res2 := <-copyResults

	err = res1
	if err == nil {
		err = res2
	}

	// TODO: this error is always shown. Look into why.
	if err != nil {
		log.Log.Errorf("error with websocket connection: %s", err)
	}
}
