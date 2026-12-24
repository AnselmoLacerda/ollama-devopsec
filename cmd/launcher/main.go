// Command launcher starts Ollama and Open WebUI with Docker Compose and opens
// the page in the browser. It needs Docker, but not a copy of the repository.
package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	devopsec "github.com/AnselmoLacerda/ollama-devopsec"
)

const (
	minDriver    = 550 // oldest NVIDIA driver that the pinned Ollama version supports
	startTimeout = 10 * time.Minute
)

// project names the Compose project and the settings folder. It is a variable
// so that a test build can use another one.
var project = "ollama-devopsec"

type launcher struct {
	docker string
	dir    string
	files  []string
}

func main() {
	model := flag.String("model", "gemma:2b", "model to download")
	port := flag.Int("port", 3000, "first local port to try for the page")
	cpu := flag.Bool("cpu", false, "do not use the GPU")
	noBrowser := flag.Bool("no-browser", false, "do not open the browser")
	noPause := flag.Bool("no-pause", false, "do not wait for Enter before closing")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [options] [start|stop]\n\nOptions:\n", filepath.Base(os.Args[0]))
		flag.PrintDefaults()
	}
	flag.Parse()

	var err error
	switch flag.Arg(0) {
	case "", "start":
		err = start(*model, *port, *cpu, !*noBrowser)
	case "stop":
		err = stop()
	default:
		flag.Usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "\nError:", err)
	}
	// Opened with a double click, the window would close before it can be read.
	if !*noPause {
		fmt.Print("\nPress Enter to close this window.")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	if err != nil {
		os.Exit(1)
	}
}

func start(model string, firstPort int, cpu, browser bool) error {
	l, err := newLauncher()
	if err != nil {
		return err
	}
	if err := l.checkConflicts(); err != nil {
		return err
	}
	if !cpu && useGPU() {
		l.files = append(l.files, "docker-compose.gpu.yaml")
	}

	port, running := l.runningPort()
	if !running {
		if port, err = freePort(firstPort); err != nil {
			return err
		}
	}

	fmt.Println("Starting Ollama and Open WebUI. The first time downloads several GB.")
	// Published on localhost only: the first account created is the administrator.
	if err := l.compose("OPEN_WEBUI_PORT=127.0.0.1:"+strconv.Itoa(port), "up", "-d"); err != nil {
		return fmt.Errorf("could not start the services: %w", err)
	}

	if l.composeQuiet("exec", "-T", "ollama", "ollama", "show", model) != nil {
		fmt.Printf("Downloading the model %s.\n", model)
		if err := l.compose("", "exec", "-T", "ollama", "ollama", "pull", model); err != nil {
			return fmt.Errorf("could not download the model %s: %w", model, err)
		}
	}

	url := "http://localhost:" + strconv.Itoa(port)
	fmt.Println("Waiting for the page. The first time can take a few minutes.")
	if err := waitHealthy("http://127.0.0.1:"+strconv.Itoa(port)+"/health", startTimeout); err != nil {
		return err
	}
	fmt.Println("\nReady:", url)
	fmt.Println("The services keep running after this window closes. To stop them, run this program with: stop")
	if browser {
		if err := openBrowser(url); err != nil {
			fmt.Println("Could not open the browser. Open the address above.")
		}
	}
	return nil
}

func stop() error {
	l, err := newLauncher()
	if err != nil {
		return err
	}
	if err := l.compose("", "stop"); err != nil {
		return fmt.Errorf("could not stop the services: %w", err)
	}
	fmt.Println("Stopped. Your models and conversations were kept.")
	return nil
}

// newLauncher checks Docker and writes the Compose files and the key.
func newLauncher() (*launcher, error) {
	docker, err := findDocker()
	if err != nil {
		return nil, err
	}
	if err := exec.Command(docker, "info").Run(); err != nil {
		return nil, errors.New("Docker is not running. Open Docker Desktop, wait until it is ready and try again")
	}
	if err := exec.Command(docker, "compose", "version").Run(); err != nil {
		return nil, errors.New("Docker Compose v2 was not found. Update Docker Desktop")
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(base, project)
	if err := writeFiles(dir); err != nil {
		return nil, err
	}
	return &launcher{docker: docker, dir: dir, files: []string{"docker-compose.yaml"}}, nil
}

// findDocker also looks outside PATH, which is short for programs that macOS
// opens from the Finder.
func findDocker() (string, error) {
	if path, err := exec.LookPath("docker"); err == nil {
		return path, nil
	}
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		for _, path := range []string{
			"/usr/local/bin/docker",
			"/opt/homebrew/bin/docker",
			filepath.Join(home, ".docker/bin/docker"),
			"/Applications/Docker.app/Contents/Resources/bin/docker",
		} {
			if _, err := os.Stat(path); err == nil {
				return path, nil
			}
		}
	}
	return "", errors.New("Docker was not found. Install Docker Desktop from https://www.docker.com/products/docker-desktop/")
}

// writeFiles updates the Compose files and creates the key only once: a new
// key would end the open sessions.
func writeFiles(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for name, data := range map[string][]byte{
		"docker-compose.yaml":     devopsec.Compose,
		"docker-compose.gpu.yaml": devopsec.ComposeGPU,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			return err
		}
	}
	env := filepath.Join(dir, ".env")
	if _, err := os.Stat(env); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	key := make([]byte, 32)
	rand.Read(key)
	return os.WriteFile(env, []byte("WEBUI_SECRET_KEY="+hex.EncodeToString(key)+"\n"), 0o600)
}

func (l *launcher) command(args ...string) *exec.Cmd {
	full := []string{"compose", "-p", project}
	for _, file := range l.files {
		full = append(full, "-f", filepath.Join(l.dir, file))
	}
	return exec.Command(l.docker, append(full, args...)...)
}

func (l *launcher) compose(env string, args ...string) error {
	cmd := l.command(args...)
	if env != "" {
		cmd.Env = append(os.Environ(), env)
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func (l *launcher) composeQuiet(args ...string) error {
	return l.command(args...).Run()
}

// checkConflicts finds containers that use the names in the Compose file but
// were created some other way. They belong to the user, so it only reports them.
func (l *launcher) checkConflicts() error {
	out, err := exec.Command(l.docker, "ps", "-a", "--format", `{{.Names}}|{{.Label "com.docker.compose.project"}}`).Output()
	if err != nil {
		return fmt.Errorf("could not list the containers: %w", err)
	}
	if found := conflicts(string(out), containerNames(devopsec.Compose), project); len(found) > 0 {
		return fmt.Errorf("these containers already exist and were not created by this program: %s.\n"+
			"Rename or remove them and try again. For example: docker rename %s %s-old",
			strings.Join(found, ", "), found[0], found[0])
	}
	return nil
}

func containerNames(compose []byte) []string {
	var names []string
	for line := range strings.Lines(string(compose)) {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "container_name:"); ok {
			names = append(names, strings.TrimSpace(name))
		}
	}
	return names
}

func conflicts(psOutput string, names []string, project string) []string {
	var found []string
	for line := range strings.Lines(psOutput) {
		name, owner, _ := strings.Cut(strings.TrimSpace(line), "|")
		for _, wanted := range names {
			if name == wanted && owner != project {
				found = append(found, name)
			}
		}
	}
	return found
}

// useGPU says whether to use the NVIDIA GPU. With an old driver Ollama falls
// back to the CPU without an error, so say it here.
func useGPU() bool {
	out, err := exec.Command("nvidia-smi", "--query-gpu=driver_version", "--format=csv,noheader").Output()
	if err != nil {
		fmt.Println("No NVIDIA GPU found: using the CPU.")
		return false
	}
	version, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	version = strings.TrimSpace(version)
	if !driverSupported(version) {
		fmt.Printf("The NVIDIA driver %s is too old: using the CPU. Update it to %d or newer to use the GPU.\n", version, minDriver)
		return false
	}
	fmt.Println("Using the NVIDIA GPU.")
	return true
}

func driverSupported(version string) bool {
	major, _, _ := strings.Cut(version, ".")
	n, err := strconv.Atoi(major)
	return err == nil && n >= minDriver
}

// runningPort returns the port of the page if the services are already running.
func (l *launcher) runningPort() (int, bool) {
	out, err := l.command("port", "open-webui", "8080").Output()
	if err != nil {
		return 0, false
	}
	return parsePort(string(out))
}

func parsePort(address string) (int, bool) {
	_, port, err := net.SplitHostPort(strings.TrimSpace(address))
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(port)
	return n, err == nil && n > 0
}

func freePort(first int) (int, error) {
	const tries = 20
	for port := first; port < first+tries && port <= 65535; port++ {
		if portFree(port) {
			return port, nil
		}
	}
	return 0, fmt.Errorf("no free port from %d on. Choose another one with -port", first)
}

// portFree tries every interface and localhost: Windows lets a program listen
// on one of them while another program uses the other.
func portFree(port int) bool {
	for _, host := range []string{"", "127.0.0.1"} {
		listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err != nil {
			return false
		}
		listener.Close()
	}
	return true
}

func waitHealthy(url string, timeout time.Duration) error {
	client := http.Client{Timeout: 5 * time.Second}
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(2 * time.Second) {
		response, err := client.Get(url)
		if err != nil {
			continue
		}
		response.Body.Close()
		if response.StatusCode == http.StatusOK {
			return nil
		}
	}
	return fmt.Errorf("the page did not respond within %s. See the log with: docker logs open-webui", timeout)
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
