// preview starts a read-only local storefront for a selling-guide shop.
package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

func main() {
	if runtime.GOOS == "windows" {
		fatal("preview is unavailable on Windows; open the shop instead using selling-guide open DIR")
	}
	if len(os.Args) != 4 {
		fatal("expected bashy, examples directory, and shop directory")
	}
	bashy, examples, shop := os.Args[1], os.Args[2], os.Args[3]
	shop, err := filepath.Abs(shop)
	if err != nil {
		fatal(err.Error())
	}
	if _, err := os.Stat(filepath.Join(shop, "cmd/server/catalog.json")); err != nil {
		fatal("shop catalog not found")
	}
	temp, err := os.MkdirTemp("", "selling-preview-")
	if err != nil {
		fatal(err.Error())
	}
	server := filepath.Join(temp, "server")
	build := exec.Command(bashy, "go", "build", "-o", server, "./cmd/server")
	build.Dir = filepath.Join(examples, "storefront")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		fatal("could not build preview: " + err.Error())
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fatal(err.Error())
	}
	addr := listener.Addr().String()
	file, err := listener.(*net.TCPListener).File()
	if err != nil {
		fatal(err.Error())
	}
	log, err := os.Create(filepath.Join(temp, "preview.log"))
	if err != nil {
		fatal(err.Error())
	}
	cmd := exec.Command(server, "-preview", "-preview-fd", "3", "-preview-temp", temp, "-addr", addr, "-dir", shop, "-data", filepath.Join(temp, "data"))
	cmd.ExtraFiles = []*os.File{file}
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		fatal(err.Error())
	}
	file.Close()
	listener.Close()
	url := "http://" + addr + "/"
	client := &http.Client{Timeout: 200 * time.Millisecond}
	for i := 0; i < 100; i++ {
		resp, e := client.Get(url)
		if e == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				fmt.Println(url)
				fmt.Printf("Preview process %d stops after eight hours.\n", cmd.Process.Pid)
				_ = cmd.Process.Release()
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = cmd.Process.Kill()
	_, _ = cmd.Process.Wait()
	fatal("preview did not start; see " + filepath.Join(temp, "preview.log"))
}
func fatal(s string) { fmt.Fprintln(os.Stderr, "preview:", s); os.Exit(1) }
