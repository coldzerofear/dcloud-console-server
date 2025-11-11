package console

import (
	"crypto/tls"
	"flag"
	"fmt"
	"net/http"

	"github.com/emicklei/go-restful/v3"
	"k8s.io/client-go/kubernetes"
	"kubevirt.io/client-go/log"
	"tydic.io/dcloud-console-server/pkg/console/authConfig"

	"tydic.io/dcloud-console-server/pkg/console/tlsconfig"
	"tydic.io/dcloud-console-server/pkg/filewatch"
)

var (
	serverPort     = uint(8768)
	defaultAddress = "0.0.0.0"

	serviceCertDir = "/tmp/dcloud-console-server-cert"
	certName       = "tls.crt"
	keyName        = "tls.key"

	configDir      = "/config"
	TlsProfileFile = "tls-profile-v1.yaml"

	disableTLS = false
)

func init() {
	flag.UintVar(&serverPort, "server-prot", serverPort, "indicate the port number occupied by the service (default: 8768)")
	flag.StringVar(&serviceCertDir, "cert-dir", serviceCertDir, "the directory where the certificate is located (default: '/tmp/dcloud-console-server-cert')")
	flag.StringVar(&configDir, "config-dir", configDir, "directory where config is located (default: '/config')")
	flag.BoolVar(&disableTLS, "disable-tls", disableTLS, "disable TLS and start the service using HTTP (default: false)")
}

func Run(cli kubernetes.Interface,
	createService func(authConfig.Reader, bool) (*restful.WebService, error),
	mutationTlsConfig func(*tls.Config)) error {

	if !disableTLS {
		log.Log.Info("enable TLS")
		authConfigReader, err := authConfig.CreateReader(cli.CoreV1().RESTClient())
		if err != nil {
			return err
		}
		defer authConfigReader.Stop()

		watch := filewatch.New()

		tlsConfigWatch := tlsconfig.NewWatch(
			configDir, TlsProfileFile,
			serviceCertDir, certName, keyName,
			authConfigReader,
		)
		tlsConfigWatch.Reload()

		if err = tlsConfigWatch.AddToFilewatch(watch); err != nil {
			return err
		}

		watchDone := make(chan struct{})
		defer close(watchDone)
		go func() {
			if err := watch.Run(watchDone); err != nil {
				log.Log.Errorf("Error running file watch: %s", err)
			}
		}()

		if service, err := createService(authConfigReader, disableTLS); err != nil {
			return err
		} else {
			restful.Add(service)
		}
		restful.Filter(restful.OPTIONSFilter())

		server := &http.Server{
			Addr: fmt.Sprintf("%s:%d", defaultAddress, serverPort),
			TLSConfig: &tls.Config{
				GetConfigForClient: func(_ *tls.ClientHelloInfo) (*tls.Config, error) {
					config, err := tlsConfigWatch.GetConfig()
					if err == nil && mutationTlsConfig != nil {
						mutationTlsConfig(config)
					}
					return config, err
				},
				GetCertificate: func(_ *tls.ClientHelloInfo) (*tls.Certificate, error) {
					// This function is not called, but it needs to be non-nil, otherwise
					// the server tries to load certificate from filenames passed to
					// ListenAndServe().
					panic("function should not be called")
				},
			},
		}

		return server.ListenAndServeTLS("", "")
	} else {
		log.Log.Info("disable TLS")
		if service, err := createService(nil, disableTLS); err != nil {
			return err
		} else {
			restful.Add(service)
		}
		restful.Filter(restful.OPTIONSFilter())

		server := &http.Server{
			Addr: fmt.Sprintf("%s:%d", defaultAddress, serverPort),
		}
		return server.ListenAndServe()
	}
}
