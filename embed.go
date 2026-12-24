// Package devopsec embeds the Compose files, so the launcher works without a
// copy of this repository.
package devopsec

import _ "embed"

//go:embed docker/docker-compose.yaml
var Compose []byte

//go:embed docker/docker-compose.gpu.yaml
var ComposeGPU []byte
