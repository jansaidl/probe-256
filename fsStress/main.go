package main

import (
	crand "crypto/rand"
	"crypto/sha256"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	numFiles      = 1000
	numGoroutines = 10
	minSize       = 1 * 1024 * 1024 // 1 MB
	maxSize       = 2 * 1024 * 1024 // 2 MB
	workDir       = "./testfiles"
)

func generateFile() (string, error) {
	size := minSize + rand.IntN(maxSize-minSize+1)
	buf := make([]byte, size)
	if _, err := crand.Read(buf); err != nil {
		return "", fmt.Errorf("rand read: %w", err)
	}

	hash := sha256.Sum256(buf)
	name := fmt.Sprintf("%x", hash)
	path := filepath.Join(workDir, name)

	if err := os.WriteFile(path, buf, 0644); err != nil {
		return "", fmt.Errorf("write file: %w", err)
	}
	return path, nil
}

func generateFiles() ([]string, error) {
	if err := os.RemoveAll(workDir); err != nil {
		return nil, fmt.Errorf("cleanup workdir: %w", err)
	}
	if err := os.MkdirAll(workDir, 0755); err != nil {
		return nil, fmt.Errorf("mkdir: %w", err)
	}
	log.Println("Cleaned up workdir.")
	paths := make([]string, 0, numFiles)
	for i := 0; i < numFiles; i++ {
		path, err := generateFile()
		if err != nil {
			return nil, err
		}
		paths = append(paths, path)
		if (i+1)%100 == 0 {
			log.Printf("Generated %d/%d files...", i+1, numFiles)
		}
	}
	return paths, nil
}

func cleanup(paths []string) {
	log.Println("Cleaning up files...")
	for _, p := range paths {
		_ = os.Remove(p)
	}
	_ = os.Remove(workDir)
	log.Println("Cleanup done.")
}

func reader(id int, paths []string, stop <-chan struct{}, wg *sync.WaitGroup, readCount *atomic.Uint64) {
	defer wg.Done()

	// schedule a random leak start between 2–10s after goroutine starts
	leakDelay := time.Duration(2+rand.IntN(9)) * time.Second
	leakAt := time.Now().Add(leakDelay)
	leaking := false
	log.Printf("Goroutine %d will start leaking in %s", id, leakDelay)

	var leak [][]byte

	for {
		select {
		case <-stop:
			log.Printf("Goroutine %d stopping (leaked %d chunks)", id, len(leak))
			return
		default:
		}

		path := paths[rand.IntN(len(paths))]
		data, err := os.ReadFile(path)
		if err != nil {
			log.Printf("Goroutine %d: read error %s: %v", id, filepath.Base(path), err)
			continue
		}

		// Verify integrity: filename must match SHA-256 of content.
		hash := sha256.Sum256(data)
		expected := fmt.Sprintf("%x", hash)
		if filepath.Base(path) != expected {
			log.Printf("Goroutine %d: INTEGRITY ERROR %s", id, filepath.Base(path))
		}

		// start leaking after the random delay
		if !leaking && time.Now().After(leakAt) {
			leaking = true
			log.Printf("Goroutine %d started leaking", id)
		}
		if leaking {
			leak = append(leak, data)
		}

		n := readCount.Add(1)
		if n%100 == 0 {
			log.Printf("Total reads: %d, leaked chunks: %d", n, len(leak))
		}
	}
}

func main() {
	if os.Getenv("XXX") != "start" {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
		<-sig
		return
	}

	log.Println("Generating files...")
	start := time.Now()
	paths, err := generateFiles()
	if err != nil {
		log.Fatalf("Failed to generate files: %v", err)
	}
	log.Printf("Generated %d files in %s", len(paths), time.Since(start).Round(time.Millisecond))

	stop := make(chan struct{})
	var wg sync.WaitGroup
	var readCount atomic.Uint64

	log.Printf("Starting %d reader goroutines...", numGoroutines)
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go reader(i+1, paths, stop, &wg, &readCount)
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	<-sig

	log.Println("Signal received, shutting down...")
	close(stop)
	wg.Wait()

	log.Printf("Total reads completed: %d", readCount.Load())
	cleanup(paths)
}
