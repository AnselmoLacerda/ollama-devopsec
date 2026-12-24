#!/bin/bash
# Runs Ollama and Open WebUI with plain "docker run", without Compose.
# Usage: WEBUI_SECRET_KEY=<key> ./ollama-docker.sh [--gpu]
set -euo pipefail

: "${WEBUI_SECRET_KEY:?set it to a value generated with: openssl rand -hex 32}"
export WEBUI_SECRET_KEY

MODEL="${MODEL:-gemma:2b}"
gpu_args=()
if [[ "${1:-}" == "--gpu" ]]; then
  gpu_args=(--gpus=all)
fi

# Shared network, so Open WebUI reaches Ollama by container name
docker network inspect ollama-net >/dev/null 2>&1 || docker network create ollama-net

# Ollama has no authentication: publish its API on localhost only
docker run -d --name ollama --network ollama-net --restart unless-stopped \
  ${gpu_args[@]+"${gpu_args[@]}"} \
  -v ollama:/root/.ollama -p 127.0.0.1:11434:11434 \
  ollama/ollama:0.40.25

docker run -d --name open-webui --network ollama-net --restart unless-stopped \
  -e OLLAMA_BASE_URL=http://ollama:11434 -e WEBUI_SECRET_KEY \
  -v open-webui:/app/backend/data -p 3000:8080 \
  ghcr.io/open-webui/open-webui:v0.14.3

# Wait for the Ollama server, then download the model
for _ in {1..30}; do
  docker exec ollama ollama list >/dev/null 2>&1 && break
  sleep 1
done
docker exec ollama ollama pull "$MODEL"

echo "Open WebUI: http://localhost:3000"
