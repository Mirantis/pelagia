---
description: How to configure Ceph pools to enable Cinder multi-backend support.
keywords: pelagia, cinder multi-backend, ceph pools, cinder backend, ceph volumes pools, cephdeployment
---

<a id="cinder-multi-backend-ceph-pools-for-cinder-multi-backend"></a>

# Configure Ceph pools for Cinder multiple backends

The `CephDeployment` custom resource (CR) supports multiple Ceph pools with the `volumes` role
to configure Cinder multiple backends in Rockoon OpenStack.

To configure Ceph pools for Cinder multiple backends:

1. In the `CephDeployment` CR, add the desired number of Ceph pools to the `pools` section with the `volumes` role:
   ```bash
   kubectl -n pelagia edit cephdeployment
   ```

     Example configuration:
     ```yaml
     spec:
       blockStorage:
         pools:
         - name: volumes
           role: volumes
           spec:
             deviceClass: hdd
             replicated:
               size: 3
         - name: volumes-backend-1
           role: volumes
           spec:
             deviceClass: hdd
             replicated:
               size: 3
         - name: volumes-backend-2
           role: volumes
           spec:
             deviceClass: hdd
             replicated:
               size: 3
     ```

2. Verify that Cinder backend pools are created and ready:
   ```bash
   kubectl -n pelagia get cephdeploymenthealth -o yaml
   ```

     Example output:
     ```yaml
     status:
       healthReport:
         rookCephObjects:
           blockStorage:
             cephBlockPools:
               volumes-hdd:
                 info:
                   failureDomain: host
                   type: Replicated
                 observedGeneration: 1
                 phase: Ready
                 poolID: 12
               volumes-backend-1-hdd:
                 info:
                   failureDomain: host
                   type: Replicated
                 observedGeneration: 1
                 phase: Ready
                 poolID: 13
               volumes-backend-2-hdd:
                 info:
                   failureDomain: host
                   type: Replicated
                 observedGeneration: 1
                 phase: Ready
                 poolID: 14
     ```

3. Obtain the name of the current Ceph client for the Cinder service:
   ```bash
   kubectl -n rook-ceph get cephclient -l cephdeployment.lcm.mirantis.com/client-role=cinder \
     -o custom-columns='NAME:.metadata.name,CLIENT:.spec.name,ROTATION:.metadata.labels.cephdeployment\.lcm\.mirantis\.com/client-rotation,LATEST:.metadata.labels.cephdeployment\.lcm\.mirantis\.com/client-latest'
   ```

     Example output:
     ```bash
     NAME                  CLIENT                ROTATION   LATEST
     cinder                cinder                0          <none>
     cinder-y5ucvajlxscd   cinder_Y5UCvaJlxScd   1          <none>
     ```

     The label in use depends on how the client is managed:

     - Clients that Pelagia creates by default have the `ROTATION` label. Pelagia generates their names,
       for example, `cinder_Y5UCvaJlxScd`. Clients created in Pelagia 2.x keep the static `cinder` name until
       the first rotation, after which Pelagia replaces them with clients that have generated names.
     - Clients defined in `spec.cephxClients` of the `CephDeployment` custom resource have the `LATEST` label
       set to `true` for the last client with the `cinder` role in the list.

     The current client is the one with `LATEST` set to `true`. If no client has this label, the current client is
     the one with the highest `ROTATION` value.

4. Verify that the added Ceph pools are accessible from the Cinder service using the `CLIENT` value obtained in the
   previous step. For example:
   ```bash
   kubectl -n openstack exec -it cinder-volume-0 -- rbd ls -p volumes-backend-1-hdd -n client.<cinderClient>
   kubectl -n openstack exec -it cinder-volume-0 -- rbd ls -p volumes-backend-2-hdd -n client.<cinderClient>
   ```

After Ceph pools become available, Rockoon will automatically specify them as an additional Cinder backend and
register as a new volume type, which you can use to create Cinder volumes.
