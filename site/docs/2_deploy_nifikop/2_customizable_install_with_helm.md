---
id: 2_customizable_install_with_helm
title: Customizable install with Helm
sidebar_label: Customizable install with Helm
---

import Tabs from '@theme/Tabs';
import TabItem from '@theme/TabItem';

## Prerequisites

- Perform any necessary [plateform-specific setup](./1_quick_start)
- [Install a Helm client](https://github.com/helm/helm#install) with a version higher than 3

## Introduction

This Helm chart install NiFiKop the Nifi Kubernetes operator to create/configure/manage NiFi
clusters in a Kubernetes Namespace.

It will use Custom Ressources Definition CRDs:

- `nificlusters.nifi.konpyutaika.com`,
- `nifiusers.nifi.konpyutaika.com`,
- `nifiusergroups.nifi.konpyutaika.com`,
- `nifiregistryclients.nifi.konpyutaika.com`,
- `nifiparametercontexts.nifi.konpyutaika.com`,
- `nifidataflows.nifi.konpyutaika.com`,
- `nifinodegroupautoscalers.nifi.konpyutaika.com`,
- `nificonnections.nifi.konpyutaika.com`,
- `nifiresources.nifi.konpyutaika.com`,

### Configuration

The following tables lists the configurable parameters of the NiFi Operator Helm chart and their default values.

| Parameter                        | Description                                                                                                                                                                          | Default                  |
| -------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------ |
| `image.repository`               | Image                                                                                                                                                                                | `konpyutaika/nifikop`    |
| `image.tag`                      | Image tag                                                                                                                                                                            | `v1.18.0-release`        |
| `image.pullPolicy`               | Image pull policy                                                                                                                                                                    | `Always`                 |
| `image.imagePullSecrets.enabled` | Enable the use of secret for docker image                                                                                                                                            | `false`                  |
| `image.imagePullSecrets.name`    | Name of the secret to connect to docker registry                                                                                                                                     | -                        |
| `certManager.enabled`            | Enable cert-manager integration. Set to `false` to have the operator issue certificates itself (see [SSL configuration](../3_manage_nifi/1_manage_clusters/1_deploy_cluster/4_ssl_configuration.md#without-cert-manager-operator-managed-pki)) | `true`                   |
| `rbacEnable`                     | If true, create & use RBAC resources                                                                                                                                                 | `true`                   |
| `labels`                         | Labels to add to all deployed resources                                                                                                                                              | `{}`                     |
| `annotations`                    | Annotations to add to all deployed resources                                                                                                                                         | `{}`                     |
| `resources`                      | Pod resource requests & limits                                                                                                                                                       | `{}`                     |
| `metrics.enabled`                | deploy service for metrics                                                                                                                                                           | `false`                  |
| `metrics.port`                   | Set port for operator metrics                                                                                                                                                        | `8081`                   |
| `metrics.secure`                 | Serve metrics over HTTPS with authn/authz. Set to `false` to serve plain HTTP                                                                                                        | `true`                   |
| `logLevel`                       | Log level to output                                                                                                                                                                  | `Info`                   |
| `logEncoding`                    | Log encoding to use. Either `json` or `console`                                                                                                                                      | `json`                   |
| `certManager.clusterScoped`      | If true setup cluster scoped resources                                                                                                                                               | `false`                  |
| `namespaces`                     | List of namespaces where the operator watches for custom resources. Empty means the release namespace only. Ignored when `watchAnyNamespace` is `true`.                             | `[]`                     |
| `watchAnyNamespace`              | Watch every namespace in the cluster. Leaves `WATCH_NAMESPACE` unset and binds the operator RBAC cluster-wide. Requires `createClusterScopedResources=true`.                         | `false`                  |
| `createClusterScopedResources`   | Create `ClusterRole`/`ClusterRoleBinding` resources. When `false`, only namespaced `Role`/`RoleBinding` are rendered in the watched namespaces (incompatible with `watchAnyNamespace` and `certManager.clusterScoped`). | `true`                   |
| `nodeSelector`                   | Node selector configuration for operator pod                                                                                                                                         | `{}`                     |
| `affinity`                       | Node affinity configuration for operator pod                                                                                                                                         | `{}`                     |
| `tolerations`                    | Toleration configuration for operator pod                                                                                                                                            | `{}`                     |
| `serviceAccount.create`          | Whether the SA creation is delegated to the chart or not                                                                                                                             | `true`                   |
| `serviceAccount.name`            | Name of the SA used for NiFiKop deployment                                                                                                                                           | release name             |
| `webhook.enabled`                | Enable webhook migration                                                                                                                                                             | `true`                   |
| `runAsUser`                      | Specify RunAsUser uid for NiFiKop operator pod                                                                                                                                       | `1000`                   |
| `additionalEnvs`                 | List of additional environment variables to set in the NiFiKop operator pod.                                                                                                         | `[]`                     |

Specify each parameter using the `--set key=value[,key=value]` argument to `helm install`. For example,

Alternatively, a YAML file that specifies the values for the above parameters can be provided while installing the chart. For example,

```console
$ helm install nifikop \
      konpyutaika/nifikop \
      -f values.yaml
```

### Installing the Chart

:::important Skip CRDs
In the case where you don't want to deploy the crds using helm (`--skip-crds`) you need to deploy manually the crds beforehand:

```bash
kubectl apply -f https://raw.githubusercontent.com/konpyutaika/nifikop/master/config/crd/bases/nifi.konpyutaika.com_nificlusters.yaml
kubectl apply -f https://raw.githubusercontent.com/konpyutaika/nifikop/master/config/crd/bases/nifi.konpyutaika.com_nifiusers.yaml
kubectl apply -f https://raw.githubusercontent.com/konpyutaika/nifikop/master/config/crd/bases/nifi.konpyutaika.com_nifiusergroups.yaml
kubectl apply -f https://raw.githubusercontent.com/konpyutaika/nifikop/master/config/crd/bases/nifi.konpyutaika.com_nifidataflows.yaml
kubectl apply -f https://raw.githubusercontent.com/konpyutaika/nifikop/master/config/crd/bases/nifi.konpyutaika.com_nifiparametercontexts.yaml
kubectl apply -f https://raw.githubusercontent.com/konpyutaika/nifikop/master/config/crd/bases/nifi.konpyutaika.com_nifiregistryclients.yaml
kubectl apply -f https://raw.githubusercontent.com/konpyutaika/nifikop/master/config/crd/bases/nifi.konpyutaika.com_nifinodegroupautoscalers.yaml
kubectl apply -f https://raw.githubusercontent.com/konpyutaika/nifikop/master/config/crd/bases/nifi.konpyutaika.com_nificonnections.yaml
kubectl apply -f https://raw.githubusercontent.com/konpyutaika/nifikop/master/config/crd/bases/nifi.konpyutaika.com_nifiresources.yaml
```

:::

:::important Conversion webhook
In case you keep the conversions webhook enabled (to handle the conversion of resources from `v1alpha1` to `v1`)
you will need to add the following settings to your yaml definition of CRDs:

```yaml
...
annotations:
    cert-manager.io/inject-ca-from: ${namespace}/${certificate_name}
...
spec:
  ...
  conversion:
    strategy: Webhook
    webhook:
      clientConfig:
        service:
          namespace: ${namespace}
          name: ${webhook_service_name}
          path: /convert
      conversionReviewVersions:
        - v1
        - v1alpha1
  ...
```

Where: 
- `namespace`: is the namespace in which you will deploy your helm chart.
- `certificate_name`: is `${helm release name}-webhook-cert`
- `webhook_service_name`: is `${helm release name}-webhook-cert`
:::

<Tabs
defaultValue="dryrun"
values={[
{ label: 'dry run', value: 'dryrun', },
{ label: 'release name', value: 'rn', },
{ label: 'set parameters', value: 'set-params', },
]
}>
<TabItem value="dryrun">

```bash
helm install nifikop konpyutaika/nifikop \
    --dry-run \
    --set logLevel=Debug \
    --set namespaces={"nifikop"}
```

</TabItem>
<TabItem value="rn">

```bash
helm install <release name> konpyutaika/nifikop
```

</TabItem>

<TabItem value="set-params">

```bash
helm install nifikop konpyutaika/nifikop --set namespaces={"nifikop"}
```

</TabItem>
</Tabs>

> the `--replace` flag allow you to reuses a charts release name

### Watched namespaces and RBAC

By default the operator watches the namespace it is installed in. To watch a fixed set of namespaces:

```console
$ helm install nifikop konpyutaika/nifikop --set namespaces={"nifi","data"}
```

To watch every namespace in the cluster:

```console
$ helm install nifikop konpyutaika/nifikop --set watchAnyNamespace=true
```

Namespaced permissions are defined once as a `ClusterRole` and bound with a `RoleBinding` in each watched
namespace, or with a single `ClusterRoleBinding` when `watchAnyNamespace=true`. A second `ClusterRole` grants
read access to `namespaces` and `nodes` (and `clusterissuers` when `certManager.clusterScoped=true`), which the
operator needs regardless of the watched namespaces.

If cluster-scoped RBAC is not permitted in your cluster, set `createClusterScopedResources=false` to render a
`Role`/`RoleBinding` pair in each watched namespace instead. This mode cannot watch all namespaces.

### Listing deployed charts

```bash
helm list
```

### Get Status for the helm deployment

```bash
helm status nifikop
```

## Uninstaling the Charts

If you want to delete the operator from your Kubernetes cluster, the operator deployment
should be deleted.

```bash
helm del nifikop
```

The command removes all the Kubernetes components associated with the chart and deletes the helm release.

:::tip
The CRD created by the chart are not removed by default and should be manually cleaned up (if required)
:::

Manually delete the CRD:

```bash
kubectl delete crd nificlusters.nifi.konpyutaika.com
kubectl delete crd nifiusers.nifi.konpyutaika.com
kubectl delete crd nifiusergroups.nifi.konpyutaika.com
kubectl delete crd nifiregistryclients.nifi.konpyutaika.com
kubectl delete crd nifiparametercontexts.nifi.konpyutaika.com
kubectl delete crd nifidataflows.nifi.konpyutaika.com
```

:::warning
If you delete the CRD then
It will delete **ALL** Clusters that has been created using this CRD!!!
Please never delete a CRD without very good care
:::

Helm always keeps records of what releases happened. Need to see the deleted releases ?

```bash
helm list --deleted
```

Need to see all of the releases (deleted and currently deployed, as well as releases that
failed) ?

```bash
helm list --all
```

Because Helm keeps records of deleted releases, a release name cannot be re-used. (If you really need to re-use a
release name, you can use the `--replace` flag, but it will simply re-use the existing release and replace its
resources.)

Note that because releases are preserved in this way, you can rollback a deleted resource, and have it re-activate.

To purge a release

```bash
helm delete --purge nifikop
```

## Troubleshooting

### Install of the CRD

By default, the chart will install the CRDs, but this installation is global for the whole
cluster, and you may want to not modify the already deployed CRDs.

In this case there is a parameter to say to not install the CRDs:

```
$ helm install --name nifikop ./helm/nifikop --set namespaces={"nifikop"} --skip-crds
```
