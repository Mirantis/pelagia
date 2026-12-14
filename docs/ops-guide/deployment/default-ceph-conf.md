---
description: Overview of default Ceph configuration options that Pelagia sets for each Ceph cluster and how to override them through extraOpts.runtimeCephConfig and extraOpts.staticCephConfig.
keywords: pelagia, ceph default config, ceph configuration options, ceph defaults
---

<a id="default-ceph-conf-ceph-default-configuration"></a>
# Ceph default configuration

Pelagia Deployment Controller enables you to specify Ceph configuration options using two
key-value sections of the `CephDeployment` CR:

* `extraOpts.runtimeCephConfig` - options that Pelagia applies at runtime using the
  `ceph config set` command
* `extraOpts.staticCephConfig` - options that Pelagia writes to the local `ceph.conf` file of
  Ceph daemon pods

## Default configuration options

Pelagia Deployment Controller sets the following default configuration options for each Ceph
cluster. To override a default, set an option with the same section and name using the field
named for each group below, unless stated otherwise:

* For the default `host` network provider, Pelagia writes the required network parameters
  to `ceph.conf`. You can change them only through the `spec.cluster.network` section of
  `CephDeployment`. Pelagia ignores these parameters in `extraOpts.staticCephConfig`:
  ```ini
  [global]
  cluster_network = <spec.cluster.network.addressRanges.cluster>
  public_network = <spec.cluster.network.addressRanges.public>
  ```
* General default static configuration options that you can override using the
  `extraOpts.staticCephConfig` parameter:
  ```ini
  [osd]
  osd_class_dir = /usr/lib64/rados-classes
  ```

* General default runtime configuration options that you can override using the
  `extraOpts.runtimeCephConfig` parameter:
  ```ini
  [global]
  mon_max_pg_per_osd = 300

  [osd]
  bdev_async_discard_threads = 1
  bdev_enable_discard = true
  ```

* If the `spec.objectStorage.objectStores` section is defined, Pelagia specifies the following
  Ceph RADOS Gateway static configuration options for each object store, for example, `rgw-store`.
  You can override them using the `extraOpts.staticCephConfig` parameter.
  ```ini
  [client.rgw.rgw.store.a]
  rgw_dns_name = rook-ceph-rgw-rgw-store.rook-ceph.svc
  ```

* For each object store, Pelagia also specifies the following Ceph RADOS Gateway runtime
  configuration options. You can override them using the `extraOpts.runtimeCephConfig` parameter.
  ```ini
  [client.rgw.rgw.store.a]
  rgw_bucket_quota_ttl = 30
  rgw_max_attr_name_len = 64
  rgw_max_attr_size = 1024
  rgw_max_attrs_num_in_req = 32
  rgw_thread_pool_size = 256
  rgw_trust_forwarded_https = true
  rgw_user_quota_bucket_sync_interval = 30
  rgw_user_quota_sync_interval = 30
  ```

## Rockoon-related default configuration options

If Pelagia is integrated with Rockoon, Pelagia Deployment Controller specifies the
OpenStack-related default configuration options for a Ceph Object Storage instance
only if both of the following conditions are met:

* The object store has `usedForOpenstack: true` in `spec.objectStorage.objectStores`
* The `openstack-rgw-creds` secret provided by Rockoon exists in the OpenStack-Ceph
  shared namespace (`openstack-ceph-shared` by default)

These options are added on top of the general Ceph RADOS Gateway defaults above:

* Ceph Object Gateway static configuration options that you can override using the `extraOpts.staticCephConfig` parameter:
  ```ini
  [client.rgw.rgw.store.a]
  rgw_keystone_accepted_roles = '_member_, Member, member, swiftoperator'
  rgw_keystone_accepted_admin_roles = 'admin, service'
  rgw_keystone_implicit_tenants = true
  ```

* Ceph Object Gateway runtime configuration options that you can override using the `extraOpts.runtimeCephConfig` parameter:
  ```ini
  [client.rgw.rgw.store.a]
  rgw_enable_usage_log = true
  rgw_enforce_swift_acls = true
  rgw_s3_auth_use_keystone = true
  rgw_swift_account_in_url = true
  rgw_swift_versioning_enabled = true
  rgw_usage_log_tick_interval = 30
  rgw_usage_log_flush_threshold = 1024
  rgw_usage_max_shards = 32
  rgw_usage_max_user_shards = 1
  ```

* Parameters for the Keystone integration taken from the `openstack-rgw-creds` secret and saved in the local `ceph.conf`:
  ```ini
  rgw_keystone_url = <keystoneAuthURL>
  rgw_keystone_admin_user = <keystoneUser>
  rgw_keystone_admin_domain = <keystoneProjectDomain>
  rgw_keystone_admin_project = <keystoneProjectName>
  ```

    The `rgw_keystone_admin_password = <keystonePassword>` parameter is set at runtime.

    On Ceph Squid, Pelagia also sets `rgw_keystone_api_version = 3`, which you cannot override.
    On Ceph Tentacle, Pelagia does not set this option.

* If the secret contains `barbican_url`, parameters for the Barbican integration are saved in the local `ceph.conf`:
  ```ini
  rgw_crypt_s3_kms_backend = barbican
  rgw_barbican_url = <barbicanURL>
  rgw_keystone_barbican_user = <keystoneUser>
  rgw_keystone_barbican_domain = <keystoneProjectDomain>
  rgw_keystone_barbican_project = <keystoneProjectName>
  ```

    The `rgw_keystone_barbican_password = <keystonePassword>` parameter is set at runtime.

!!! info "See also"

    [CephDeployment custom resource](../../custom-resources/cephdeployment.md#cephdeployment-cephdeployment-custom-resource)
