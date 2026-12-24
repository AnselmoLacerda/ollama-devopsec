package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	devopsec "github.com/AnselmoLacerda/ollama-devopsec"
)

func TestDriverSupported(t *testing.T) {
	for version, want := range map[string]bool{
		"532.09": false, "549.99": false, "550.54.14": true, "610.10": true, "": false, "N/A": false,
	} {
		if got := driverSupported(version); got != want {
			t.Errorf("driverSupported(%q) = %v, want %v", version, got, want)
		}
	}
}

func TestContainerNames(t *testing.T) {
	want := []string{"ollama", "open-webui"}
	if got := containerNames(devopsec.Compose); !slices.Equal(got, want) {
		t.Errorf("containerNames = %v, want %v", got, want)
	}
}

func TestConflicts(t *testing.T) {
	ps := "ollama|\r\nopen-webui|ollama-devopsec\nollama-old|\nother|x\n"
	got := conflicts(ps, []string{"ollama", "open-webui"}, "ollama-devopsec")
	if !slices.Equal(got, []string{"ollama"}) {
		t.Errorf("conflicts = %v, want [ollama]", got)
	}
}

func TestParsePort(t *testing.T) {
	if port, ok := parsePort("127.0.0.1:3001\r\n"); !ok || port != 3001 {
		t.Errorf("parsePort = %d, %v", port, ok)
	}
	for _, address := range []string{"", "invalid IP:0", ":0"} {
		if _, ok := parsePort(address); ok {
			t.Errorf("parsePort(%q) accepted", address)
		}
	}
}

func TestFreePortSkipsBusyPort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	busy := listener.Addr().(*net.TCPAddr).Port
	port, err := freePort(busy)
	if err != nil || port == busy {
		t.Errorf("freePort(%d) = %d, %v", busy, port, err)
	}
}

func TestWriteFilesKeepsKey(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "settings")
	read := func() string {
		if err := writeFiles(dir); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, ".env"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	first := read()
	key, ok := strings.CutPrefix(strings.TrimSpace(first), "WEBUI_SECRET_KEY=")
	if !ok || len(key) != 64 {
		t.Errorf("unexpected .env format")
	}
	if read() != first {
		t.Error("the key changed on the second run")
	}
}

func TestWaitHealthy(t *testing.T) {
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	defer server.Close()
	if err := waitHealthy(server.URL, time.Second); err != nil {
		t.Error(err)
	}
	status = http.StatusServiceUnavailable
	if waitHealthy(server.URL, time.Second) == nil {
		t.Error("accepted an unhealthy server")
	}
}
