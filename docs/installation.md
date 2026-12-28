# Installation

This covers the sandbox. Running Pandarun as a system service is not documented yet.

## Requirements

- Linux 5.19 or newer with cgroup v2.
- [isolate](https://github.com/ioi/isolate) at commit `4d629ab` or newer. Version 2.7 itself lacks a fix that matters when a program leaves many processes behind (issue #202).
- The toolchains you want to offer, installed in a system directory such as `/usr`. A toolchain in a home directory, such as Node.js from nvm, is not visible in the sandbox.

Isolate is installed setuid root, and every local user can run it.

## Install isolate

On Debian or Ubuntu:

```sh
sudo apt install build-essential git libcap-dev libseccomp-dev libsystemd-dev pkg-config
git clone https://github.com/ioi/isolate
cd isolate
git checkout 4d629ab653523932da45ae8717062ba02e985a9c
make isolate isolate-cg-keeper default.cf systemd/isolate.service
sudo make install
```

Reserve user and group IDs for the sandboxes. Pick a range that no other entry in these files uses:

```sh
echo 'isolate:200000:1000' | sudo tee -a /etc/subuid
echo 'isolate:200000:1000' | sudo tee -a /etc/subgid
```

## Limit sandbox storage

Without this step a program could fill the disk. On a tmpfs, files count toward the program's memory limit, and the total size is capped. It uses RAM only for files that exist.

Create `/etc/systemd/system/var-local-lib-isolate.mount`:

```ini
[Unit]
Description=Size-limited storage for isolate sandboxes
Before=isolate.service

[Mount]
What=tmpfs
Where=/var/local/lib/isolate
Type=tmpfs
Options=size=256m,nr_inodes=16k,mode=0755,nosuid,nodev

[Install]
WantedBy=multi-user.target
```

Then start both units:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now var-local-lib-isolate.mount isolate.service
```

## Check the result

```sh
pandarun doctor
```

It runs small test programs, prints a fix for each failed check, and exits with status 1 if any check failed. It changes no settings. Restart the server after fixing a problem, because the sandbox and the toolchains are only checked at startup.

## Swap

Swap can stay enabled. When a memory limit is set, isolate turns swap off for the sandbox itself.

## One server per host

Run only one Pandarun server on a host, even on different ports. Every server uses the same isolate box IDs, starting at 0, so a second one would delete the sandboxes of the first. For the same reason, do not use low box IDs for other isolate work on that host.
