//go:build ignore

// Build the six CLI archives from the module root with go run ./scripts/release.go.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const toolchain = "go1.26.12"

type entry struct {
	name string
	mode os.FileMode
	data []byte
}

func archive(files []entry, windows bool) ([]byte, error) {
	var buf bytes.Buffer
	if windows {
		z := zip.NewWriter(&buf)
		for _, f := range files {
			h := &zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)}
			h.SetMode(f.mode)
			w, err := z.CreateHeader(h)
			if err != nil {
				return nil, err
			}
			if _, err = w.Write(f.data); err != nil {
				return nil, err
			}
		}
		if err := z.Close(); err != nil {
			return nil, err
		}
	} else {
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		for _, f := range files {
			h := &tar.Header{Name: f.name, Mode: int64(f.mode), Size: int64(len(f.data)), Format: tar.FormatUSTAR}
			if err := tw.WriteHeader(h); err != nil {
				return nil, err
			}
			if _, err := tw.Write(f.data); err != nil {
				return nil, err
			}
		}
		if err := tw.Close(); err != nil {
			return nil, err
		}
		if err := gz.Close(); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

func goCommand(args ...string) *exec.Cmd {
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), args...)
	cmd.Env = append(os.Environ(), "GOENV=off", "GOTOOLCHAIN=local", "GOWORK=off", "GOFLAGS=", "GOEXPERIMENT=",
		"CGO_ENABLED=0", "GOAMD64=v1", "GOARM64=v8.0")
	cmd.Stderr = os.Stderr
	return cmd
}

func run() error {
	if runtime.Version() != toolchain {
		return fmt.Errorf("release builds require %s", toolchain)
	}
	raw, err := goCommand("run", "-mod=readonly", "./cmd/airilyio", "--version").Output()
	if err != nil {
		return err
	}
	tag := "v" + strings.TrimSpace(string(raw))
	if !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(tag) {
		return fmt.Errorf("invalid CLI version")
	}
	out := filepath.Join("dist", tag)
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		return fmt.Errorf("choose a clean output directory, %s is in use", out)
	}
	work, err := os.MkdirTemp("", "airilyio-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	license, err := os.ReadFile("LICENSE")
	if err != nil {
		return err
	}
	docs, err := os.ReadFile("docs/cli.md")
	if err != nil {
		return err
	}
	var sums strings.Builder
	archives := make(map[string][]byte)
	for _, system := range []string{"darwin", "linux", "windows"} {
		for _, arch := range []string{"amd64", "arm64"} {
			binary, suffix := "airilyio", "tar.gz"
			if system == "windows" {
				binary, suffix = "airilyio.exe", "zip"
			}
			path := filepath.Join(work, binary)
			cmd := goCommand("build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -buildid=", "-o", path, "./cmd/airilyio")
			cmd.Env = append(cmd.Env, "GOOS="+system, "GOARCH="+arch)
			if err := cmd.Run(); err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if err := os.Remove(path); err != nil {
				return err
			}
			payload, err := archive([]entry{{binary, 0755, data}, {"LICENSE", 0644, license}, {"cli.md", 0644, docs}}, system == "windows")
			if err != nil {
				return err
			}
			name := fmt.Sprintf("airilyio-%s-%s-%s.%s", tag, system, arch, suffix)
			archives[name] = payload
			fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(payload), name)
			fmt.Println(name)
		}
	}
	if err := os.Mkdir(out, 0755); err != nil {
		return err
	}
	for name, payload := range archives {
		if err := os.WriteFile(filepath.Join(out, name), payload, 0644); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(out, "SHA256SUMS"), []byte(sums.String()), 0644)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
