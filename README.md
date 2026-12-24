# Ollama DevOpSec

Docker and Kubernetes configurations to run [Ollama](https://ollama.com) with [Open WebUI](https://openwebui.com).

## Contents

| Path | Purpose |
| --- | --- |
| `docker/docker-compose.yaml` | Ollama and Open WebUI |
| `docker/docker-compose.gpu.yaml` | Adds NVIDIA GPU support |
| `docker/ollama-docker.sh` | Same setup with plain `docker run` |
| `kubernetes/` | Kubernetes manifests |
| `cmd/launcher/` | Program for Windows and macOS that starts everything |
| `prerequisites/nvidia-container-toolkit.sh` | Installs the NVIDIA Container Toolkit (Debian/Ubuntu) |

## Prerequisites

- Docker with Compose v2, or a Kubernetes cluster with a default StorageClass
- For GPU: NVIDIA driver 550 or newer. On Linux, also run `./prerequisites/nvidia-container-toolkit.sh` (it restarts Docker); Docker Desktop on Windows does not need it

```sh
git clone https://github.com/AnselmoLacerda/ollama-devopsec.git
cd ollama-devopsec
```

## Launcher for Windows and macOS

A single program that starts Ollama and Open WebUI, downloads a model and opens the browser. It needs [Docker Desktop](https://www.docker.com/products/docker-desktop/) open, but not a copy of this repository.

1. Download the zip for your system from the [releases page](https://github.com/AnselmoLacerda/ollama-devopsec/releases) and extract it: `windows-amd64`, `macos-arm64` (Apple Silicon) or `macos-amd64` (Intel).
2. Open the program. It is not signed, so the system shows a warning the first time:
    - Windows: **More info**, then **Run anyway**.
    - macOS: try to open it once, then **System Settings > Privacy & Security > Open Anyway**.

From a terminal it also accepts options (on Windows, use `.\ollama-devopsec.exe`):

```sh
./ollama-devopsec -model gemma:2b -port 3000
./ollama-devopsec stop
./ollama-devopsec -help
```

- The page is available on this computer only. If the port is in use, the next free one is used.
- An NVIDIA GPU is used if the driver is 550 or newer. On macOS, Docker has no access to the GPU, so models run on the CPU.
- If you already have containers named `ollama` or `open-webui`, the program stops and does not change them.
- The key and the Compose files are kept in `%AppData%\ollama-devopsec` or `~/Library/Application Support/ollama-devopsec`.

To build it, install Go and run `go build ./cmd/launcher`. To publish a release, push a tag such as `v1.0.0`.

## Docker

1. Create `.env` and set `WEBUI_SECRET_KEY` to the output of `openssl rand -hex 32`:

    ```sh
    cd docker
    cp .env.example .env
    ```

2. Start the services:

    ```sh
    docker compose up -d
    ```

    With an NVIDIA GPU:

    ```sh
    docker compose -f docker-compose.yaml -f docker-compose.gpu.yaml up -d
    ```

3. Download a model:

    ```sh
    docker compose exec ollama ollama pull gemma:2b
    ```

    With a GPU, run a prompt and check that `PROCESSOR` shows `GPU`. With an older driver, Ollama falls back to the CPU without an error:

    ```sh
    docker compose exec ollama ollama run gemma:2b "Hello"
    docker compose exec ollama ollama ps
    ```

4. Open <http://localhost:3000> and create the first account, which becomes the administrator.

    The first start downloads an embedding model, so the page can take a few minutes to respond.

## Kubernetes

1. Create the secret. It is not stored in this repository:

    ```sh
    kubectl create secret generic open-webui-secret --from-literal=web-secret="$(openssl rand -hex 32)"
    ```

2. Deploy and wait for the pods:

    ```sh
    kubectl apply -f kubernetes/
    kubectl rollout status deployment/ollama
    kubectl rollout status deployment/open-webui --timeout=10m
    ```

3. Download a model:

    ```sh
    kubectl exec deploy/ollama -- ollama pull gemma:2b
    ```

4. Forward the port, then open <http://localhost:3000>:

    ```sh
    kubectl port-forward service/open-webui 3000:8080
    ```

For GPU nodes, uncomment `nvidia.com/gpu` in `kubernetes/ollama-deployment.yaml`.

## Security notes

- Ollama has no authentication. Compose does not publish its port, the script publishes it on localhost only, and Kubernetes limits access with a NetworkPolicy, which needs a network plugin that enforces it.
- Open WebUI is published on all interfaces over plain HTTP. Put it behind a TLS reverse proxy before exposing it.
- Image versions are pinned. Update them deliberately, in the Compose file, the script and the manifests.

## License

MIT. See [LICENSE](LICENSE).
