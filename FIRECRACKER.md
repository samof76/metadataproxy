# Testing metadataproxy with Firecracker VMs

This document covers how to test the metadata proxy intercepting calls from Firecracker microVMs via tap interfaces.

## Prerequisites

- EC2 instance (or any Linux host with KVM)
- Docker installed
- Firecracker binary and a running microVM with tap networking (see [Appendix](#appendix-firecracker-on-cachyos))

## 1. Build and run the proxy

```sh
git checkout upgrade/python313-uv
docker build -t metadataproxy:latest .

# Run with host networking so iptables REDIRECT works
docker run -d \
  --name metadataproxy \
  --net=host \
  -e DEFAULT_ROLE="your-test-role" \
  -e DEFAULT_ACCOUNT_ID="123456789012" \
  -e MOCK_API=True \
  -e PORT=8000 \
  -v /var/run/docker.sock:/var/run/docker.sock \
  metadataproxy:latest
```

Start with `MOCK_API=True` to validate the interception path without needing real IAM roles. Remove it once plumbing is confirmed.

## 2. Set up iptables to intercept metadata calls from tap0

```sh
# Redirect 169.254.169.254:80 traffic arriving on tap0 to the proxy
sudo iptables -t nat -A PREROUTING \
  -i tap0 \
  -d 169.254.169.254 -p tcp --dport 80 \
  -j REDIRECT --to-port 8000
```

For multiple tap interfaces:

```sh
sudo iptables -t nat -A PREROUTING \
  -i tap+ \
  -d 169.254.169.254 -p tcp --dport 80 \
  -j REDIRECT --to-port 8000
```

## 3. Ensure the host can route tap traffic

```sh
# Enable IP forwarding (likely already on for Firecracker)
sudo sysctl -w net.ipv4.ip_forward=1

# Host must own 169.254.169.254 for REDIRECT to work
sudo ip addr add 169.254.169.254/32 dev lo 2>/dev/null || true
```

## 4. Test from inside a Firecracker VM

```sh
curl http://169.254.169.254/latest/meta-data/instance-id
# Expected (mock): i-mockedid

curl http://169.254.169.254/latest/meta-data/iam/security-credentials/
# Expected: the role name from DEFAULT_ROLE
```

## 5. Verify on the host

```sh
# Proxy logs
docker logs -f metadataproxy

# Confirm iptables rule is being hit
sudo iptables -t nat -L PREROUTING -v -n | grep 169.254
```

## Debugging

```sh
# Test proxy directly from host
curl http://localhost:8000/latest/meta-data/

# Sniff traffic on tap0
sudo tcpdump -i tap0 -n host 169.254.169.254

# Watch NAT packet counters increment
sudo iptables -t nat -L PREROUTING -v
```

## Rollback

```sh
sudo iptables -t nat -D PREROUTING -i tap+ -d 169.254.169.254 -p tcp --dport 80 -j REDIRECT --to-port 8000
docker rm -f metadataproxy
sudo ip addr del 169.254.169.254/32 dev lo 2>/dev/null || true
```

---

## Appendix: Firecracker on CachyOS

### KVM access

Firecracker uses KVM and needs read/write access:

```bash
sudo setfacl -m u:$USER:rw /dev/kvm
```

### Check system requirements

```bash
git clone git@github.com:firecracker-microvm/firecracker.git
cd firecracker
sudo ./tools/devtool checkenv # This should show no errors
```

### Download Firecracker

```bash
cd /tmp
release_url="https://github.com/firecracker-microvm/firecracker/releases"
latest=$(basename $(curl -fsSLI -o /dev/null -w "%{url_effective}" "$release_url/latest"))
arch=$(uname -m)
curl -L "$release_url/download/$latest/firecracker-$latest-$arch.tgz" | tar -xz
```

Move the binary to your working directory:

```bash
mkdir ~/sa/firecracker-getting-started
mv release-$latest-$(uname -m)/firecracker-$latest-$(uname -m) ~/sa/firecracker-getting-started/firecracker
```

> **TODO:** This is not there in their official documentation — send them a PR.

### Download kernel and rootfs

Download the [kernel](https://s3.amazonaws.com/spec.ccfc.min/img/quickstart_guide/x86_64/kernels/vmlinux.bin) and [rootfs](https://s3.amazonaws.com/spec.ccfc.min/img/quickstart_guide/x86_64/rootfs/bionic.rootfs.ext4) and move them to the working directory:

```bash
mv ~/Downloads/vmlinux.bin ~/sa/firecracker-getting-started/hello-vmlinux.bin
mv ~/Downloads/bionicrootfs.ext4 ~/sa/firecracker-getting-started/hello-rootfs.ext4
```

### Start Firecracker

Start `firecracker` in one terminal from `~/sa/firecracker-getting-started`:

```bash
./firecracker --api-sock /tmp/firecracker.sock
```

> All of the following will be done from another terminal in the same directory.

### Configure and boot the VM

Set the guest kernel:

```bash
curl --unix-socket /tmp/firecracker.sock -i \
  -X PUT 'http://localhost/boot-source'   \
  -H 'Accept: application/json'           \
  -H 'Content-Type: application/json'     \
  -d "{
        \"kernel_image_path\": \"/home/msv/sa/firecracker-getting-started/hello-vmlinux.bin\",
        \"boot_args\": \"console=ttyS0 reboot=k panic=1 pci=off\"
   }"
```

Set the rootfs:

```bash
curl --unix-socket /tmp/firecracker.sock -i \
  -X PUT 'http://localhost/drives/rootfs' \
  -H 'Accept: application/json'           \
  -H 'Content-Type: application/json'     \
  -d "{
        \"drive_id\": \"rootfs\",
        \"path_on_host\": \"/home/msv/sa/firecracker-getting-started/hello-rootfs.ext4\",
        \"is_root_device\": true,
        \"is_read_only\": false
   }"
```

Start the machine:

```bash
curl --unix-socket /tmp/firecracker.sock -i \
  -X PUT 'http://localhost/actions'       \
  -H  'Accept: application/json'          \
  -H  'Content-Type: application/json'    \
  -d '{
      "action_type": "InstanceStart"
   }'
```

This drops you into the root shell of the Firecracker VM in the terminal where you started firecracker.

### Shutdown the VM

```bash
curl --unix-socket /tmp/firecracker.sock -i \
  -X PUT 'http://localhost/actions'       \
  -H  'Accept: application/json'          \
  -H  'Content-Type: application/json'    \
  -d '{
      "action_type": "SendCtrlAltDel"
   }'
```

### Customizing VM resources

The default microVM has 1 vCPU and 128 MiB RAM. To customize (e.g. 2 vCPUs, 1024 MiB RAM), issue this before `InstanceStart`:

```sh
curl --unix-socket /tmp/firecracker.sock -i  \
  -X PUT 'http://localhost/machine-config' \
  -H 'Accept: application/json'            \
  -H 'Content-Type: application/json'      \
  -d '{
      "vcpu_count": 2,
      "mem_size_mib": 1024,
      "ht_enabled": false
  }'
```

### Using a config file instead of the API

Boot without the API socket by passing `--config-file`:

```sh
./firecracker --api-sock /tmp/firecracker.sock --config-file <path_to_config.json>
```

The config JSON **must** contain kernel and rootfs configuration. All other resources are optional.

Example `config.json`:

```json
{
  "boot-source": {
    "kernel_image_path": "/home/msv/sa/firecracker-getting-started/hello-vmlinux.bin",
    "boot_args": "console=ttyS0 reboot=k panic=1 pci=off",
    "initrd_path": null
  },
  "drives": [
    {
      "drive_id": "rootfs",
      "partuuid": null,
      "is_root_device": true,
      "cache_type": "Unsafe",
      "is_read_only": false,
      "path_on_host": "/home/msv/sa/firecracker-getting-started/hello-rootfs.ext4",
      "io_engine": "Sync",
      "rate_limiter": null,
      "socket": null
    }
  ]
}
```
