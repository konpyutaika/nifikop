package certmanagerpki

import (
	"context"
	"crypto/x509"
	"fmt"

	certv1 "github.com/cert-manager/cert-manager/pkg/apis/certmanager/v1"
	certmeta "github.com/cert-manager/cert-manager/pkg/apis/meta/v1"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	v1 "github.com/konpyutaika/nifikop/api/v1"
	"github.com/konpyutaika/nifikop/pkg/errorfactory"
	certutil "github.com/konpyutaika/nifikop/pkg/util/cert"
	pkicommon "github.com/konpyutaika/nifikop/pkg/util/pki"
)

// reissueUserCertificatesIfCAChanged clears certificate secrets whose leaf TLS
// credentials are not signed by the cluster's current CA. cert-manager then
// re-issues them immediately instead of waiting until each certificate's renewal
// time — required when the CA key rotates and trust material updates before some
// node certificates expire.
func (c *certManager) reissueUserCertificatesIfCAChanged(ctx context.Context, logger zap.Logger) error {
	caPEM, err := c.currentClusterCACertPEM(ctx)
	if err != nil {
		return err
	}
	if len(caPEM) == 0 {
		return nil
	}
	caCert, err := certutil.DecodeCertificate(caPEM)
	if err != nil {
		return errorfactory.New(errorfactory.InternalError{}, err, "could not parse cluster CA certificate")
	}

	users, err := c.nifiUsersForCluster(ctx)
	if err != nil {
		return err
	}

	for _, user := range users {
		if err := c.reissueUserCertificateIfStale(ctx, logger, user, caCert); err != nil {
			return err
		}
	}
	return nil
}

func (c *certManager) nifiUsersForCluster(ctx context.Context) ([]*v1.NifiUser, error) {
	list := &v1.NifiUserList{}
	if err := c.client.List(ctx, list, client.InNamespace(c.cluster.Namespace)); err != nil {
		return nil, errorfactory.New(errorfactory.APIFailure{}, err, "could not list nifi users")
	}
	users := make([]*v1.NifiUser, 0, len(list.Items))
	for i := range list.Items {
		u := &list.Items[i]
		if !userBelongsToCluster(u, c.cluster) {
			continue
		}
		users = append(users, u)
	}
	return users, nil
}

func userBelongsToCluster(user *v1.NifiUser, cluster *v1.NifiCluster) bool {
	ref := user.Spec.ClusterRef
	if ref.Name != cluster.Name {
		return false
	}
	if ref.Namespace != "" && ref.Namespace != cluster.Namespace {
		return false
	}
	return true
}

func (c *certManager) reissueUserCertificateIfStale(ctx context.Context, logger zap.Logger, user *v1.NifiUser, ca *x509.Certificate) error {
	secret := &corev1.Secret{}
	err := c.client.Get(ctx, types.NamespacedName{Name: user.Spec.SecretName, Namespace: user.Namespace}, secret)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return errorfactory.New(errorfactory.APIFailure{}, err, "could not get user certificate secret")
	}

	leafPEM := secret.Data[corev1.TLSCertKey]
	if len(leafPEM) == 0 {
		return nil
	}

	if leafSignedByCA(leafPEM, ca) {
		return nil
	}

	logger.Info("Cluster CA changed; requesting cert-manager to re-issue user certificate",
		zap.String("clusterName", c.cluster.Name),
		zap.String("user", user.Name),
		zap.String("secret", secret.Name))

	return c.clearCertificateSecretForReissue(ctx, secret)
}

func leafSignedByCA(leafPEM []byte, ca *x509.Certificate) bool {
	leaf, err := certutil.DecodeCertificate(leafPEM)
	if err != nil {
		return false
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	_, err = leaf.Verify(x509.VerifyOptions{Roots: roots})
	return err == nil
}

func (c *certManager) clearCertificateSecretForReissue(ctx context.Context, secret *corev1.Secret) error {
	updated := secret.DeepCopy()
	for _, key := range []string{
		corev1.TLSCertKey,
		corev1.TLSPrivateKeyKey,
		v1.CoreCACertKey,
		v1.TLSJKSKeyStore,
		v1.TLSJKSTrustStore,
	} {
		delete(updated.Data, key)
	}
	if err := c.client.Update(ctx, updated); err != nil {
		return errorfactory.New(errorfactory.APIFailure{}, err, "could not clear certificate secret for re-issue")
	}
	return nil
}

func (c *certManager) currentClusterCACertPEM(ctx context.Context) ([]byte, error) {
	ssl := c.cluster.Spec.ListenersConfig.SSLSecrets
	if ssl == nil {
		return nil, nil
	}

	if ssl.IssuerRef != nil {
		return c.caPEMFromIssuerRef(ctx, ssl.IssuerRef)
	}

	secretName := fmt.Sprintf(pkicommon.NodeCACertTemplate, c.cluster.Name)
	return c.caPEMFromSecret(ctx, types.NamespacedName{Name: secretName, Namespace: c.cluster.Namespace})
}

func (c *certManager) caPEMFromIssuerRef(ctx context.Context, ref *certmeta.ObjectReference) ([]byte, error) {
	if ref == nil {
		return nil, nil
	}
	switch ref.Kind {
	case certv1.ClusterIssuerKind:
		issuer := &certv1.ClusterIssuer{}
		if err := c.client.Get(ctx, types.NamespacedName{Name: ref.Name}, issuer); err != nil {
			if apierrors.IsNotFound(err) {
				return nil, errorfactory.New(errorfactory.ResourceNotReady{}, err, "cluster issuer not found")
			}
			return nil, errorfactory.New(errorfactory.APIFailure{}, err, "could not get cluster issuer")
		}
		if issuer.Spec.CA == nil {
			return nil, nil
		}
		return c.caPEMFromSecret(ctx, types.NamespacedName{Name: issuer.Spec.CA.SecretName, Namespace: c.cluster.Namespace})
	default:
		issuer := &certv1.Issuer{}
		ns := c.cluster.Namespace
		if err := c.client.Get(ctx, types.NamespacedName{Name: ref.Name, Namespace: ns}, issuer); err != nil {
			if apierrors.IsNotFound(err) {
				return nil, errorfactory.New(errorfactory.ResourceNotReady{}, err, "issuer not found")
			}
			return nil, errorfactory.New(errorfactory.APIFailure{}, err, "could not get issuer")
		}
		if issuer.Spec.CA == nil {
			return nil, nil
		}
		return c.caPEMFromSecret(ctx, types.NamespacedName{Name: issuer.Spec.CA.SecretName, Namespace: ns})
	}
}

func (c *certManager) caPEMFromSecret(ctx context.Context, name types.NamespacedName) ([]byte, error) {
	secret := &corev1.Secret{}
	if err := c.client.Get(ctx, name, secret); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, errorfactory.New(errorfactory.APIFailure{}, err, "could not get CA secret")
	}
	if pem := secret.Data[corev1.TLSCertKey]; len(pem) > 0 {
		return pem, nil
	}
	return secret.Data[v1.CoreCACertKey], nil
}