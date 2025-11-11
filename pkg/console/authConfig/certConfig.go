package authConfig

import (
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/client-go/tools/cache"
	"kubevirt.io/client-go/kubecli"
)

const (
	kubevirtNamespace     = "kubevirt"
	virtHandlerSecretName = "kubevirt-virt-handler-certs"
)

type CertReader interface {
	GetCertAndKeyBytes() ([]byte, []byte, error)
	Stop()
}

type virtHandlerCertReader struct {
	informer cache.SharedIndexInformer
	stop     chan struct{}
	done     chan struct{}
}

func NewVirtHandlerCertReader(client kubecli.KubevirtClient) (CertReader, error) {
	lw := cache.NewListWatchFromClient(client.CoreV1().RESTClient(), "secrets", kubevirtNamespace,
		fields.OneTermEqualSelector("metadata.name", virtHandlerSecretName))
	// Resulting resync period will be between 12 and 24 hours, like the default for k8s
	resync := resyncPeriod(12 * time.Hour)
	informer := cache.NewSharedIndexInformer(lw, &corev1.Secret{}, resync, cache.Indexers{})

	stopInformer := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		informer.Run(stopInformer)
	}()

	// TODO: allow to interrupt WaitForCacheSync()
	if !cache.WaitForCacheSync(make(chan struct{}), informer.HasSynced) {
		close(stopInformer)
		<-done
		return nil, fmt.Errorf("timed out waiting for caches to sync")
	}

	return &virtHandlerCertReader{
		informer: informer,
		stop:     stopInformer,
		done:     done,
	}, nil
}

func (s *virtHandlerCertReader) GetCertAndKeyBytes() ([]byte, []byte, error) {
	secret, err := s.getSecret()
	if err != nil {
		return nil, nil, err
	}
	return secret.Data["tls.crt"], secret.Data["tls.key"], nil
}

func (s *virtHandlerCertReader) getSecret() (*corev1.Secret, error) {
	secret, exists, err := s.informer.GetStore().GetByKey(fmt.Sprintf("%s/%s", kubevirtNamespace, virtHandlerSecretName))
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("secret %s/%s not found", kubevirtNamespace, virtHandlerSecretName)
	}
	return secret.(*corev1.Secret), nil
}

func (s *virtHandlerCertReader) Stop() {
	close(s.stop)
	<-s.done
}
