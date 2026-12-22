package certmanagerpki

import (
	"context"
	"crypto/x509"
	"testing"

	certv1 "github.com/cert-manager/cert-manager/pkg/apis/certmanager/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	v1 "github.com/konpyutaika/nifikop/api/v1"
	certutil "github.com/konpyutaika/nifikop/pkg/util/cert"
	pkicommon "github.com/konpyutaika/nifikop/pkg/util/pki"
)

func testScheme() *runtime.Scheme {
	s := runtime.NewScheme()
	_ = certv1.AddToScheme(s)
	_ = v1.SchemeBuilder.AddToScheme(s)
	_ = corev1.AddToScheme(s)
	return s
}

func TestLeafSignedByCA_rejectsUnrelatedCertificate(t *testing.T) {
	caPEM, _, _, err := certutil.GenerateTestCert()
	if err != nil {
		t.Fatal(err)
	}
	caCert, err := certutil.DecodeCertificate(caPEM)
	if err != nil {
		t.Fatal(err)
	}

	leafPEM, _, _, err := certutil.GenerateTestCert()
	if err != nil {
		t.Fatal(err)
	}

	if leafSignedByCA(leafPEM, caCert) {
		t.Fatal("expected unrelated leaf certificate to be rejected")
	}
}

func TestReissueUserCertificateIfStale_clearsSecretWhenCANoLongerSignsLeaf(t *testing.T) {
	ctx := context.Background()
	cluster := newMockCluster()

	caSecret := newCASecret()
	caSecret.Namespace = cluster.Namespace
	caPEM := caSecret.Data[corev1.TLSCertKey]
	caCert, err := certutil.DecodeCertificate(caPEM)
	if err != nil {
		t.Fatal(err)
	}

	staleLeafPEM, _, _, err := certutil.GenerateTestCert()
	if err != nil {
		t.Fatal(err)
	}

	controller := pkicommon.ControllerUserForCluster(cluster)
	userSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      controller.Spec.SecretName,
			Namespace: cluster.Namespace,
		},
		Data: map[string][]byte{
			corev1.TLSCertKey:        staleLeafPEM,
			corev1.TLSPrivateKeyKey:  []byte("key"),
			v1.CoreCACertKey:         staleLeafPEM,
			v1.TLSJKSKeyStore:        []byte("ks"),
			v1.TLSJKSTrustStore:      []byte("ts"),
			v1.PasswordKey:           []byte("password"),
		},
	}

	liveUser := controller.DeepCopy()
	liveUser.UID = "uid-1"

	manager := &certManager{
		cluster: cluster,
		client: fake.NewClientBuilder().
			WithScheme(testScheme()).
			WithObjects(caSecret, userSecret, liveUser).
			Build(),
	}

	if err := manager.reissueUserCertificateIfStale(ctx, *log, liveUser, caCert); err != nil {
		t.Fatal(err)
	}

	updated := &corev1.Secret{}
	namespacedName := types.NamespacedName{Name: userSecret.Name, Namespace: userSecret.Namespace}
	if err := manager.client.Get(ctx, namespacedName, updated); err != nil {
		t.Fatal(err)
	}

	if len(updated.Data[corev1.TLSCertKey]) != 0 {
		t.Fatal("expected stale tls.crt to be cleared")
	}
	if string(updated.Data[v1.PasswordKey]) != "password" {
		t.Fatal("expected JKS password to be preserved")
	}
}

func TestLeafSignedByCA_acceptsLeafSignedByCA(t *testing.T) {
	caSecret := newCASecret()
	caCert, err := certutil.DecodeCertificate(caSecret.Data[corev1.TLSCertKey])
	if err != nil {
		t.Fatal(err)
	}
	leafPEM, _, err := signTestLeafWithCA(caCert, caSecret.Data[corev1.TLSPrivateKeyKey], "leaf")
	if err != nil {
		t.Fatal(err)
	}
	if !leafSignedByCA(leafPEM, caCert) {
		leaf, lerr := certutil.DecodeCertificate(leafPEM)
		if lerr != nil {
			t.Fatal(lerr)
		}
		roots := x509.NewCertPool()
		roots.AddCert(caCert)
		if _, verr := leaf.Verify(x509.VerifyOptions{Roots: roots}); verr != nil {
			t.Fatal(verr)
		}
		t.Fatal("expected leaf signed by CA to be accepted")
	}
}

func TestReissueUserCertificateIfStale_keepsLeafSignedByCurrentCA(t *testing.T) {
	ctx := context.Background()
	cluster := newMockCluster()

	caSecret := newCASecret()
	caPEM := caSecret.Data[corev1.TLSCertKey]
	caKey := caSecret.Data[corev1.TLSPrivateKeyKey]
	caCert, err := certutil.DecodeCertificate(caPEM)
	if err != nil {
		t.Fatal(err)
	}

	leafPEM, _, err := signTestLeafWithCA(caCert, caKey, "test-controller")
	if err != nil {
		t.Fatal(err)
	}

	controller := pkicommon.ControllerUserForCluster(cluster)
	userSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      controller.Spec.SecretName,
			Namespace: cluster.Namespace,
		},
		Data: map[string][]byte{
			corev1.TLSCertKey:   leafPEM,
			corev1.TLSPrivateKeyKey: caKey,
			v1.CoreCACertKey:    caPEM,
		},
	}

	liveUser := controller.DeepCopy()
	liveUser.UID = "uid-1"

	manager := &certManager{
		cluster: cluster,
		client: fake.NewClientBuilder().
			WithScheme(testScheme()).
			WithObjects(caSecret, userSecret, liveUser).
			Build(),
	}

	if err := manager.reissueUserCertificateIfStale(ctx, *log, liveUser, caCert); err != nil {
		t.Fatal(err)
	}

	updated := &corev1.Secret{}
	namespacedName := types.NamespacedName{Name: userSecret.Name, Namespace: userSecret.Namespace}
	if err := manager.client.Get(ctx, namespacedName, updated); err != nil {
		t.Fatal(err)
	}
	if len(updated.Data[corev1.TLSCertKey]) == 0 {
		t.Fatal("expected leaf certificate signed by current CA to be kept")
	}
}