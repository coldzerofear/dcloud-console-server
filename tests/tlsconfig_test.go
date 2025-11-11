package tests

import (
	"context"
	"crypto/tls"
	"time"

	apiv1 "tydic.io/dcloud-console-server/api/v1"

	"sigs.k8s.io/yaml"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	core "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"tydic.io/dcloud-console-server/pkg/console"
)

var _ = Describe("TLS config", func() {

	Context("with changed ConfigMap", func() {
		AfterEach(func() {
			RevertToOriginalConfigMap()
		})

		It("should reload config at runtime", func() {
			tlsProfile := &apiv1.TlsProfile{
				Ciphers: []string{
					"TLS_AES_128_GCM_SHA256",
					"TLS_AES_256_GCM_SHA384",
					"TLS_CHACHA20_POLY1305_SHA256",
				},
				MinTLSVersion: apiv1.VersionTLS13,
			}

			tlsProfileYaml, err := yaml.Marshal(tlsProfile)
			Expect(err).ToNot(HaveOccurred())

			UpdateConfigMap(func(configMap *core.ConfigMap) {
				configMap.Data[console.TlsProfileFile] = string(tlsProfileYaml)
			})

			Eventually(func(g Gomega) {
				connState, err := getTlsConnectionState()
				Expect(err).ToNot(HaveOccurred())

				Expect(connState.CipherSuite).To(BeElementOf(
					tls.TLS_AES_128_GCM_SHA256,
					tls.TLS_AES_256_GCM_SHA384,
					tls.TLS_CHACHA20_POLY1305_SHA256,
				))
				Expect(connState.Version).To(BeNumerically(">=", tls.VersionTLS13))
			}, 1*time.Minute, time.Second).Should(Succeed())
		})

		It("should use default config if file does not exist", func() {
			err := ApiClient.CoreV1().ConfigMaps(DeploymentNamespace).Delete(context.TODO(), configMapName, metav1.DeleteOptions{})
			Expect(err).ToNot(HaveOccurred())

			Eventually(func(g Gomega) {
				connState, err := getTlsConnectionState()
				Expect(err).ToNot(HaveOccurred())
				Expect(connState.Version).To(BeNumerically(">=", tls.VersionTLS10))
			}, 1*time.Minute, time.Second).Should(Succeed())
		})

		It("should reload config if file recreated after deletion", func() {
			Eventually(func() error {
				foundConfig, err := ApiClient.CoreV1().ConfigMaps(DeploymentNamespace).Get(context.TODO(), configMapName, metav1.GetOptions{})
				if err != nil {
					return err
				}

				delete(foundConfig.Data, console.TlsProfileFile)

				_, err = ApiClient.CoreV1().ConfigMaps(DeploymentNamespace).Update(context.TODO(), foundConfig, metav1.UpdateOptions{})
				return err
			}, 1*time.Minute, time.Second).Should(Succeed())

			// Wait until default values take effect
			Eventually(func(g Gomega) {
				connState, err := getTlsConnectionState()
				Expect(err).ToNot(HaveOccurred())
				Expect(connState.Version).To(BeNumerically(">=", tls.VersionTLS10))
			}, 1*time.Minute, time.Second).Should(Succeed())

			// Recreate file
			tlsProfile := &apiv1.TlsProfile{
				Ciphers: []string{
					"TLS_AES_128_GCM_SHA256",
					"TLS_AES_256_GCM_SHA384",
					"TLS_CHACHA20_POLY1305_SHA256",
				},
				MinTLSVersion: apiv1.VersionTLS13,
			}

			tlsProfileYaml, err := yaml.Marshal(tlsProfile)
			Expect(err).ToNot(HaveOccurred())

			Eventually(func() error {
				foundConfig, err := ApiClient.CoreV1().ConfigMaps(DeploymentNamespace).Get(context.TODO(), configMapName, metav1.GetOptions{})
				if err != nil {
					return err
				}

				if foundConfig.Data == nil {
					foundConfig.Data = make(map[string]string)
				}
				foundConfig.Data[console.TlsProfileFile] = string(tlsProfileYaml)

				_, err = ApiClient.CoreV1().ConfigMaps(DeploymentNamespace).Update(context.TODO(), foundConfig, metav1.UpdateOptions{})
				return err
			}, 1*time.Minute, time.Second).Should(Succeed())

			Eventually(func(g Gomega) {
				connState, err := getTlsConnectionState()
				Expect(err).ToNot(HaveOccurred())

				Expect(connState.CipherSuite).To(BeElementOf(
					tls.TLS_AES_128_GCM_SHA256,
					tls.TLS_AES_256_GCM_SHA384,
					tls.TLS_CHACHA20_POLY1305_SHA256,
				))
				Expect(connState.Version).To(BeNumerically(">=", tls.VersionTLS13))
			}, 1*time.Minute, time.Second).Should(Succeed())
		})
	})

	It("should fail if client certificate is not provided", func() {
		_, _, err := httpGet("https://"+testHostname+"/apis/"+apiv1.Group+"/"+apiv1.Version+"/", "", PortForwardClient)
		Expect(err).To(MatchError(ContainSubstring("bad certificate")))
	})

})

func getTlsConnectionState() (tls.ConnectionState, error) {
	conn, err := GetApiConnection()
	if err != nil {
		return tls.ConnectionState{}, err
	}

	tlsConn := tls.Client(conn, &tls.Config{InsecureSkipVerify: true})
	defer tlsConn.Close()

	err = tlsConn.Handshake()
	if err != nil {
		return tls.ConnectionState{}, err
	}

	return tlsConn.ConnectionState(), nil
}
