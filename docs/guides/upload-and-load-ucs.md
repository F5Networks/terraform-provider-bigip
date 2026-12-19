---
page_title: "Uploading and loading a UCS backup on an rSeries/F5OS tenant"
description: |-
  How to use scripts/upload-and-load-ucs.sh to upload a UCS (User Configuration Set) archive to a deployed BIG-IP rSeries/VELOS tenant via the iControl REST file-transfer API and load it with `tmsh load sys ucs ... platform-migrate` via this provider's bigip_command resource.
---

# Uploading and loading a UCS backup on an rSeries/F5OS tenant

`scripts/upload-and-load-ucs.sh` is Phase 7 of an iSeries -> rSeries (F5OS)
migration workflow (see the [overall migration
flow](iseries-to-rseries-migration-flow.html) for the full phase sequence,
and [Generating and downloading a UCS
backup](generate-ucs-backup.html) for Phase 2, which produces the archive
this script consumes). It uploads a UCS archive to a deployed BIG-IP
tenant via the iControl REST bulk file-transfer API
(`/mgmt/shared/file-transfer/ucs-uploads/<filename>`), then loads it on
the tenant using this provider's [`bigip_command`](../resources/bigip_command.html)
resource (`tmsh load sys ucs <filename> platform-migrate`).

This script runs directly against the tenant's own management IP, not
through `terraform-provider-f5os`. That provider's responsibility ends at
deploying the tenant (Phase 6); once deployed, a tenant is an ordinary
BIG-IP, and both uploading and loading a UCS on it are plain BIG-IP /
iControl REST operations, the mirror image of what `generate-ucs-backup.sh`
already does for downloading in Phase 2.

This is a standalone shell script, not a Terraform resource or data
source you write into your own configuration -- run it directly:

```sh
BIGIP_HOST=10.2.2.1 BIGIP_USER=admin BIGIP_PASSWORD=secret \
  ./scripts/upload-and-load-ucs.sh migration-output/dc1-switch01/migration-backup.ucs
```

## Why `platform-migrate` instead of a plain `load sys ucs`

A plain `load sys ucs` restores the UCS's own network configuration
verbatim, which would overwrite the VLANs, interfaces, and self IPs
already configured on the target tenant in the earlier F5OS-side phases
(Phase 3 through Phase 6) with the source iSeries device's network
config. The `platform-migrate` option instead reconciles the UCS's
non-network configuration (e.g. LTM/GTM/ASM objects, certificates, local
users) against the platform-specific objects already present on the
target, leaving the target's own network setup in place. Always use
`platform-migrate` when loading a UCS onto an rSeries/F5OS tenant as part
of this migration flow; never a plain `load sys ucs`.

## Why not just `terraform apply` a plain `bigip_command` resource

Same reasoning as [Phase 2's generate-ucs-backup.sh
script](generate-ucs-backup.html#why-not-just-terraform-apply-a-plain-bigip_command-resource):
loading a non-trivial UCS can run long enough (minutes, not seconds) that
the device's own `restjavad` request-processing timeout expires before
the load finishes, which kills the child `tmsh` process outright. Loading
a UCS can also briefly restart management-plane services, which can drop
the HTTP connection that a synchronous `terraform apply` is waiting on.

To avoid both problems, this script's `bigip_command` backgrounds the
actual `tmsh load` the same way `generate-ucs-backup.sh` backgrounds its
save, then polls a completion sentinel in the load's own log file on the
device rather than relying on the outer `terraform apply` call. The
polling loop also tolerates transient `curl` failures during the wait,
since those are expected if the load restarts a management-plane service
mid-poll.

## Prerequisites

- `terraform` CLI, `curl`, `jq`, and `dd` in `PATH`.
- Network access from wherever you run the script to the tenant's
  management address.
- A BIG-IP account on the tenant with permission to run `tmsh load sys
  ucs ... platform-migrate`, to read the load's log file under `/tmp` via
  `util/bash`, and to upload to
  `/mgmt/shared/file-transfer/ucs-uploads/`.
- The tenant must already be deployed and reachable on its management IP
  (Phase 6), and the target VLAN/interface/LAG layout should already be
  in place before loading the UCS.

## Environment variables

Same convention as the provider itself, plus a few script-specific knobs:

| Variable | Required | Default | Description |
|---|---|---|---|
| `BIGIP_HOST` | yes | -- | Management address of the deployed tenant |
| `BIGIP_USER` | yes | -- | BIG-IP username |
| `BIGIP_PASSWORD` | yes | -- | BIG-IP password |
| `BIGIP_PORT` | no | `443` | Management port |
| `BIGIP_VERIFY_CERT_DISABLE` | no | `true` | Set to `false` to enforce TLS certificate verification -- applies to this script's own `curl` calls (the pre-check, chunked upload, and load-polling requests) in addition to the Terraform provider's HTTP client |
| `BIGIP_TRUSTED_CERT_PATH` | no | -- | Path to a CA bundle PEM to verify the tenant's certificate against, when `BIGIP_VERIFY_CERT_DISABLE=false` and the certificate isn't already trusted by the system CA store. Passed to `curl` via `--cacert` and to the provider via its own support for this variable |
| `BIGIP_PROVIDER_BINARY` | no | -- | Path to an already-built `terraform-provider-bigip` binary (see [Provider binary resolution](#provider-binary-resolution)) |
| `TEEM_DISABLE` | no | `true` | Passed through to the provider |
| `UCS_UPLOAD_CHUNK_SIZE_BYTES` | no | `1048576` | Upload chunk size (1 MiB) |
| `UCS_LOAD_POLL_INTERVAL_SECONDS` | no | `15` | How often to poll for load completion |
| `UCS_LOAD_POLL_TIMEOUT_SECONDS` | no | `3600` | Give up waiting for the load after this long (60 minutes -- loads can take longer than saves and may include a management-plane restart) |

## Usage

```sh
./scripts/upload-and-load-ucs.sh <local_ucs_path> [ucs_filename] [workdir]
```

- `local_ucs_path` (required, positional) -- path to the UCS archive on
  local disk, e.g. the output of
  [`generate-ucs-backup.sh`](generate-ucs-backup.html).
- `ucs_filename` (optional, positional) -- name to give the archive on
  the tenant. Defaults to the basename of `local_ucs_path`; a `.ucs`
  extension is added automatically if not already present.
- `workdir` (optional, positional) -- the Terraform working directory
  used to run the `bigip_command` resource. Defaults to a fresh
  `mktemp -d`.

Example:

```sh
BIGIP_HOST=10.2.2.1 BIGIP_USER=admin BIGIP_PASSWORD='...' \
  ./scripts/upload-and-load-ucs.sh \
  migration-output/dc1-switch01/migration-backup.ucs \
  migration-backup.ucs \
  /tmp/dc1-switch01-ucs-load-tf
```

## What the script does

1. Uploads the local UCS archive to
   `POST /mgmt/shared/file-transfer/ucs-uploads/<ucs_filename>` in
   `UCS_UPLOAD_CHUNK_SIZE_BYTES`-sized chunks using the `Content-Range`
   request header (BIG-IP's documented bulk file-transfer pattern, the
   upload-side counterpart of the `ucs-downloads` endpoint
   `generate-ucs-backup.sh` already downloads from). A file uploaded here
   is placed directly where `tmsh load sys ucs` expects to find it -- no
   separate copy/move step is needed on the device.
2. Verifies the uploaded archive appears in `GET /mgmt/tm/sys/ucs` before
   proceeding. This check matches against whichever of
   `apiRawValues.filename`, a top-level `filename`, or `name` a given
   TMOS version actually populates for `sys/ucs` list items, since this
   has been observed to vary across versions (same as
   `generate-ucs-backup.sh`'s equivalent check).
3. Generates a minimal `main.tf` declaring a single `bigip_command`
   resource whose `commands` entry runs the backgrounded `tmsh load sys
   ucs <filename> platform-migrate` (see [above](#why-not-just-terraform-apply-a-plain-bigip_command-resource)),
   then runs `terraform init` and `terraform apply -auto-approve` against
   it. The apply itself only launches the background load -- it does not
   wait for the load to finish.
4. Polls the load's own log file on the device (via `util/bash`, every
   `UCS_LOAD_POLL_INTERVAL_SECONDS`) for a `UCS_LOAD_EXIT_CODE:<n>`
   sentinel line that the backgrounded command appends only once `tmsh
   load` itself has actually exited. Transient `curl` failures during
   this wait are treated as "not done yet" rather than a hard error,
   since the load can briefly restart management-plane services. A
   non-zero exit code, or the sentinel never appearing within
   `UCS_LOAD_POLL_TIMEOUT_SECONDS`, fails the script with an error
   pointing at `/var/log/restjavad.0.log` and the load's log file on the
   device.

## Output

The UCS archive uploaded to the tenant and loaded with `tmsh load sys ucs
<filename> platform-migrate`, confirmed via the load's own sentinel exit
code. The Terraform working directory (`workdir`) is left in place
afterward for inspection/debugging; nothing in it is cleaned up
automatically except the temporary provider plugin/CLI-config files and
upload staging files (see [Provider binary resolution](#provider-binary-resolution)).

## Provider binary resolution

Same mechanism as
[`generate-ucs-backup.sh`](generate-ucs-backup.html#provider-binary-resolution):
`bigip_command` has been part of every published provider version for a
long time, so falling back to the published registry provider is always
safe here. The script tries, in order:

1. **`BIGIP_PROVIDER_BINARY`**, if set -- copied in as-is.
2. **`go build`** from the repo this script lives in, resolved from the
   script's own file path (not your current working directory).
3. **The published `F5Networks/bigip` provider from the Terraform
   Registry**, if neither of the above is available (`go` not installed,
   the script copied out of its repo checkout, or the local build fails).

Whichever binary is used, the script wires it up automatically via a
generated Terraform CLI
[`dev_overrides` config](https://developer.hashicorp.com/terraform/cli/config/config-file#development-overrides-for-provider-developers)
(`TF_CLI_CONFIG_FILE`).
