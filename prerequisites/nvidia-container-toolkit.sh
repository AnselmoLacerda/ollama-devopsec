#!/bin/bash
# Installs the NVIDIA Container Toolkit on Debian/Ubuntu and enables it in Docker.
# The NVIDIA driver itself must already be installed (check with: nvidia-smi).
set -euo pipefail

KEYRING=/usr/share/keyrings/nvidia-container-toolkit-keyring.gpg

# Add the GPG key
curl -fsSL https://nvidia.github.io/libnvidia-container/gpgkey |
  sudo gpg --dearmor --yes -o "$KEYRING"

# Add the APT repository
curl -fsSL https://nvidia.github.io/libnvidia-container/stable/deb/nvidia-container-toolkit.list |
  sed "s#deb https://#deb [signed-by=$KEYRING] https://#g" |
  sudo tee /etc/apt/sources.list.d/nvidia-container-toolkit.list

sudo apt-get update
sudo apt-get install -y nvidia-container-toolkit

# Register the NVIDIA runtime in Docker (this restarts Docker and its containers)
sudo nvidia-ctk runtime configure --runtime=docker
sudo systemctl restart docker
