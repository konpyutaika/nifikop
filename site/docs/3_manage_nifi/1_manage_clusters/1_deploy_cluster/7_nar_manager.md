---
id: 7_nar_manager
title: NAR Manager (NiFi 2.x)
sidebar_label: NAR Manager (NiFi 2.x)
---

NiFi 2.x includes a **NAR Manager**. You can install custom NAR bundles (processors, controller services and so on) on a running cluster through the NiFi REST API or UI, without rebuilding the NiFi image or restarting the nodes.

This page describes how the NAR Manager works on a cluster deployed by NiFiKop, the permissions it needs and how to keep uploaded NARs across pod restarts.

## How it works

### Uploading a NAR

You upload a NAR to any node of the cluster. That node replicates the upload to every connected node, and each node stores the NAR in its NAR repository. You need **write** on the `/controller` global policy to upload a NAR. Users in the [managed-admins group](../../2_manage_users_and_accesses/3_managed_groups.md) have this policy.

```console
curl --cacert ca.crt --cert admin.crt --key admin.key \
  -X POST \
  -H "Content-Type: application/octet-stream" \
  -H "Filename: my-custom-processors-1.0.0.nar" \
  --data-binary @my-custom-processors-1.0.0.nar \
  https://<nifi-host>:<port>/nifi-api/controller/nar-manager/nars/content
```

:::note
NiFi rejects an upload if any node of the cluster is not connected. A node that is restarting or being scaled out when you upload does not receive the NAR from the upload. It must get the NAR from the coordinator later, as described in the next section.
:::

### Synchronization when a node starts

The upload only reaches the nodes that are connected at that moment. When a node starts later, for example after a rolling upgrade, a pod reschedule, a scale out or an auto-scaling event, it asks the **cluster coordinator** for the NARs it is missing. Before the node loads the flow, it:

1. Lists the coordinator's NARs: `GET /nifi-api/controller/nar-manager/nars`.
2. Downloads each NAR that it doesn't have, or whose digest differs from its local copy: `GET /nifi-api/controller/nar-manager/nars/{id}/content`.

The node sends these requests over mutual TLS and authenticates with **its own node certificate**. Both endpoints require **read on the `/controller` global policy**, so every node identity must have that policy.

## Required permission: `managed-nodes` needs read on `/controller`

On a TLS-secured cluster, NiFiKop creates one `NifiUser` for each node and adds them all to the operator-managed `<cluster>.managed-nodes` `NifiUserGroup` (see [Managed groups](../../2_manage_users_and_accesses/3_managed_groups.md)). This group grants the policies that nodes need to talk to each other, including **read on `/controller`**, which the NAR Manager synchronization requires.

:::warning
NiFiKop versions before this fix did not grant read on `/controller` to the `managed-nodes` group. On those versions, the coordinator returns `403 Forbidden` when a node tries to list its NARs, and NiFi does not retry the request. What happens next depends on the node's local state:

- **The node has NARs in its local NAR repository** (for example, the repository is on a persistent volume): NiFi stops the startup with
  `Failed to synchronize NARs from cluster coordinator [...]`, and the pod restarts in a loop.
- **The node's local NAR repository is empty** (the default: the repository is on the container filesystem, which is reset on every pod restart): NiFi logs
  `Failed to synchronize NARs from cluster coordinator [...] no local NARs found` and keeps starting. But the components that come from the custom NARs are ghosted on that node, so it fails to sync the flow and can't join the cluster.
:::

### Workaround for older NiFiKop versions

If you can't upgrade NiFiKop yet, grant the policy yourself. Create a `NifiUserGroup` that contains the node users and only gives them read on `/controller`:

```yaml
apiVersion: nifi.konpyutaika.com/v1
kind: NifiUserGroup
metadata:
  name: nar-manager-node-sync
spec:
  clusterRef:
    name: mynifi
    namespace: nifi
  usersRef:
    # One entry per node: use the node NifiUsers the operator created
    # (named after the node hostname, or after spec.nodeUserIdentityTemplate if set).
    # List them with: kubectl get nifiusers -n nifi
    - name: mynifi-1-node.mynifi-headless.nifi.svc.cluster.local
      namespace: nifi
    - name: mynifi-2-node.mynifi-headless.nifi.svc.cluster.local
      namespace: nifi
    - name: mynifi-3-node.mynifi-headless.nifi.svc.cluster.local
      namespace: nifi
  accessPolicies:
    - type: global
      action: read
      resource: /controller
```

Keep `usersRef` up to date when you scale the cluster. The operator keeps the built-in `managed-nodes` group up to date by itself, so this is one more reason to upgrade.

If you use your own authorizer (see [Custom User Authorizer](./6_users_authorization/1_custom_user_authorizer.md)) and don't let NiFiKop manage users and groups, grant read on `/controller` to every node identity in your authorizer configuration instead.

## Keeping NARs across pod restarts

By default, NiFi 2.x stores uploaded NARs in `./nar_repository`, which in a NiFiKop pod is `/opt/nifi/nifi-current/nar_repository`. NiFiKop doesn't mount a volume at this path, so a restarted pod comes up with an empty NAR repository and downloads every NAR from the coordinator again. This works as long as the node has the `/controller` read permission described above. Startup takes a little longer, and the node depends on the coordinator having the NARs.

To keep the NARs on disk across restarts, mount a persistent volume at the NAR repository path with `storageConfigs` (see [Nodes configuration](./2_nodes_configuration.md)):

```yaml
apiVersion: nifi.konpyutaika.com/v1
kind: NifiCluster
...
spec:
  nodeConfigGroups:
    default_group:
      storageConfigs:
        - mountPath: "/opt/nifi/nifi-current/nar_repository"
          name: nar-repository
          reclaimPolicy: Delete
          pvcSpec:
            accessModes:
              - ReadWriteOnce
            storageClassName: "standard"
            resources:
              requests:
                storage: 2Gi
```

:::note
When the NAR repository is persistent, a node that fails to synchronize with the coordinator refuses to start rather than risk running different code from the rest of the cluster. So the `/controller` read permission is required in this setup as well.
:::

## Troubleshooting

Look for these messages in the logs of a node that is starting (`kubectl logs <pod> -c nifi`):

| Message | Meaning |
| ------- | ------- |
| `Synchronizing NARs with cluster coordinator` | The node started synchronizing. |
| `Cluster coordinator returned N NAR summaries` | The node listed the coordinator's NARs. |
| `Downloading NAR [...] from cluster coordinator [...]` | The node is downloading a NAR it is missing. |
| `Current node is the cluster coordinator: NAR synchronization disabled` | This node is the coordinator, so there's nothing to synchronize. |
| `Failed to synchronize NARs from cluster coordinator [...]` with `403` | The node identity can't read `/controller`. See [Required permission](#required-permission-managed-nodes-needs-read-on-controller). |

To check what the `managed-nodes` group grants:

```console
kubectl get nifiusergroups.nifi.konpyutaika.com -n nifi mynifi.managed-nodes -o yaml
```

The `accessPolicies` list must contain:

```yaml
- type: global
  action: read
  resource: /controller
```
