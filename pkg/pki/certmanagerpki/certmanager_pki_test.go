package certmanagerpki

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"reflect"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes/scheme"

	common2 "github.com/konpyutaika/nifikop/api/v1"
	"github.com/konpyutaika/nifikop/pkg/common"
	"github.com/konpyutaika/nifikop/pkg/errorfactory"
	certutil "github.com/konpyutaika/nifikop/pkg/util/cert"
	pkicommon "github.com/konpyutaika/nifikop/pkg/util/pki"
)

var log = common.CustomLogger().Named("testing")

func signTestLeafWithCA(caCert *x509.Certificate, caKeyPEM []byte, commonName string) (certPEM, keyPEM []byte, err error) {
	block, _ := pem.Decode(caKeyPEM)
	if block == nil {
		return nil, nil, fmt.Errorf("could not decode CA private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		parsed, err = x509.ParsePKCS1PrivateKey(block.Bytes)
		if err != nil {
			return nil, nil, err
		}
	}
	caSigner, ok := parsed.(crypto.Signer)
	if !ok {
		return nil, nil, fmt.Errorf("CA private key is not a signer")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, caCert, &key.PublicKey, caSigner)
	if err != nil {
		return nil, nil, err
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM, nil
}

func populateUserSecretData(caSecret *corev1.Secret, commonName string) (map[string][]byte, error) {
	caCert, err := certutil.DecodeCertificate(caSecret.Data[corev1.TLSCertKey])
	if err != nil {
		return nil, err
	}
	cert, key, err := signTestLeafWithCA(caCert, caSecret.Data[corev1.TLSPrivateKeyKey], commonName)
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		corev1.TLSCertKey:        cert,
		corev1.TLSPrivateKeyKey:  key,
		common2.CoreCACertKey:    caSecret.Data[corev1.TLSCertKey],
		common2.TLSJKSKeyStore:   []byte("keystore"),
		common2.TLSJKSTrustStore: []byte("truststore"),
		common2.PasswordKey:      []byte("password"),
	}, nil
}

func newNodeServerSecret(caSecret *corev1.Secret, nodeId int32) (*corev1.Secret, error) {
	secret := &corev1.Secret{}
	secret.Name = fmt.Sprintf(pkicommon.NodeServerCertTemplate, "test", nodeId)
	secret.Namespace = "test-namespace"
	data, err := populateUserSecretData(caSecret, secret.Name)
	if err != nil {
		return nil, err
	}
	secret.Data = data
	return secret, nil
}

func newControllerSecret(caSecret *corev1.Secret) (*corev1.Secret, error) {
	secret := &corev1.Secret{}
	secret.Name = fmt.Sprintf("%s-controller", "test")
	secret.Namespace = "test-namespace"
	data, err := populateUserSecretData(caSecret, secret.Name)
	if err != nil {
		return nil, err
	}
	secret.Data = data
	return secret, nil
}

func newCASecret() *corev1.Secret {
	secret := &corev1.Secret{}
	secret.Name = fmt.Sprintf(pkicommon.NodeCACertTemplate, "test")
	secret.Namespace = "test-namespace"
	cert, key, err := newTestCACertificate()
	if err != nil {
		panic(err)
	}
	secret.Data = map[string][]byte{
		corev1.TLSCertKey:       cert,
		corev1.TLSPrivateKeyKey: key,
		common2.CoreCACertKey:   cert,
	}
	return secret
}

func newTestCACertificate() (certPEM, keyPEM []byte, err error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "test-ca"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM, nil
}

func newPreCreatedSecret() *corev1.Secret {
	secret := &corev1.Secret{}
	secret.Name = "test-provided-ca"
	secret.Namespace = "test-namespace"
	cert, key, err := newTestCACertificate()
	if err != nil {
		panic(err)
	}
	secret.Data = map[string][]byte{
		common2.CAPrivateKeyKey: key,
		common2.CACertKey:       cert,
	}
	return secret
}

func TestFinalizePKI(t *testing.T) {
	manager := newMock(newMockCluster())

	if err := manager.FinalizePKI(context.Background(), *log); err != nil {
		t.Error("Expected no error on finalize, got:", err)
	}
}

func TestReconcilePKI(t *testing.T) {
	ctx := context.Background()
	cluster := newMockCluster()

	// Populate user and CA secrets before reconciling so certificate validation can succeed.
	manager := newMock(cluster)
	caSecret := newCASecret()
	for _, node := range cluster.Spec.Nodes {
		nodeSecret, err := newNodeServerSecret(caSecret, node.Id)
		if err != nil {
			t.Fatal(err)
		}
		manager.client.Create(ctx, nodeSecret)
	}
	controllerSecret, err := newControllerSecret(caSecret)
	if err != nil {
		t.Fatal(err)
	}
	manager.client.Create(ctx, controllerSecret)
	manager.client.Create(ctx, caSecret)

	if err := manager.ReconcilePKI(ctx, *log, scheme.Scheme, []string{}); err != nil {
		t.Error("Expected successful reconcile, got:", err)
	}

	// ReconcilePKI blocks until each NifiUser certificate secret is populated.
	manager = newMock(cluster)
	if err := manager.ReconcilePKI(ctx, *log, scheme.Scheme, []string{}); err == nil {
		t.Error("Expected error before user certificate secrets exist")
	} else if reflect.TypeOf(err) != reflect.TypeOf(errorfactory.ResourceNotReady{}) {
		t.Error("Expected not ready error, got:", reflect.TypeOf(err), err)
	}

	cluster.Spec.ListenersConfig.SSLSecrets.Create = false
	cluster.Spec.ListenersConfig.SSLSecrets.TLSSecretName = "test-provided-ca"
	manager = newMock(cluster)
	if err := manager.ReconcilePKI(ctx, *log, scheme.Scheme, []string{}); err == nil {
		t.Error("Expected error got nil")
	} else if reflect.TypeOf(err) != reflect.TypeOf(errorfactory.ResourceNotReady{}) {
		t.Error("Expected not ready error, got:", reflect.TypeOf(err))
	}
	provided := newPreCreatedSecret()
	manager.client.Create(ctx, provided)
	providedCA := &corev1.Secret{Data: map[string][]byte{
		corev1.TLSCertKey:       provided.Data[common2.CACertKey],
		corev1.TLSPrivateKeyKey: provided.Data[common2.CAPrivateKeyKey],
	}}
	for _, node := range cluster.Spec.Nodes {
		nodeSecret, err := newNodeServerSecret(providedCA, node.Id)
		if err != nil {
			t.Fatal(err)
		}
		manager.client.Create(ctx, nodeSecret)
	}
	// Provided-CA mode uses tlsSecretName for the CA; the controller user certificate
	// still needs its own secret at the controller identity name.
	controllerSecret, err = newControllerSecret(providedCA)
	if err != nil {
		t.Fatal(err)
	}
	manager.client.Create(ctx, controllerSecret)
	if err = manager.ReconcilePKI(ctx, *log, scheme.Scheme, []string{}); err != nil {
		t.Error("Expected successful reconcile, got:", err)
	}
}
