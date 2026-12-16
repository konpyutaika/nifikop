---
id: 7_nar_manager
title: NAR Manager (NiFi 2.x)
sidebar_label: NAR Manager (NiFi 2.x)
---

NiFi 2.x includes a NAR Manager. You can install custom NARs on a running cluster through the REST API or UI, with no image rebuild. An uploaded NAR is replicated to every connected node. A node that starts later, for example after a rolling upgrade, a reschedule or a scale out, downloads the NARs it is missing from the cluster coordinator, using its own node identity.

## Required permission

To download NARs from the coordinator, a node identity needs **read on the `/controller` global policy** (see the `nar-manager` endpoints in the [NiFi REST API documentation](https://nifi.apache.org/docs/nifi-docs/rest-api/index.html)). The operator-managed `managed-nodes` group grants it (see [Managed groups](../../2_manage_users_and_accesses/3_managed_groups.md)).

:::warning
NiFiKop v1.18.0 and earlier do not grant this permission. On those versions, the coordinator answers `403` to the node's request, the node logs `Failed to synchronize NARs from cluster coordinator`, and it either fails to start or can't join the cluster.
:::

### Workaround for older NiFiKop versions

Create a `NifiUserGroup` that grants read on `/controller` to the node users. List the node users with `kubectl get nifiusers -n <namespace>`:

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
    - name: mynifi-1-node.mynifi-headless.nifi.svc.cluster.local
      namespace: nifi
    - name: mynifi-2-node.mynifi-headless.nifi.svc.cluster.local
      namespace: nifi
  accessPolicies:
    - type: global
      action: read
      resource: /controller
```

Update `usersRef` when you scale the cluster. If you use a [custom authorizer](./6_users_authorization/1_custom_user_authorizer.md), grant read on `/controller` to every node identity in its configuration instead.

## Keeping NARs across pod restarts

NiFi stores uploaded NARs in `/opt/nifi/nifi-current/nar_repository`, which NiFiKop doesn't put on a volume. A restarted pod downloads all of its NARs from the coordinator again. To keep them on disk across restarts, mount a volume at that path with `storageConfigs` (see [Nodes configuration](./2_nodes_configuration.md)):

```yaml
storageConfigs:
  - mountPath: "/opt/nifi/nifi-current/nar_repository"
    name: nar-repository
    pvcSpec:
      accessModes:
        - ReadWriteOnce
      resources:
        requests:
          storage: 2Gi
```
