package main

import (
	"crypto/rand"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	dir := flag.String("dir", "", "adresář, do kterého se bude zapisovat")
	workers := flag.Int("workers", 8, "počet paralelních zapisovačů")
	files := flag.Int("files", 1000, "počet souborů, které se dokola přepisují")
	size := flag.Int("size", 64*1024, "velikost jednoho souboru v bajtech")
	flag.Parse()

	if *dir == "" {
		if flag.NArg() > 0 {
			*dir = flag.Arg(0)
		} else {
			log.Fatal("použití: writer [-workers 8] [-files 1000] [-size 65536] <adresář>")
		}
	}

	if err := os.MkdirAll(*dir, 0o755); err != nil {
		log.Fatalf("nelze vytvořit adresář %s: %v", *dir, err)
	}

	log.Printf("zapisuji do %s: %d workerů, %d souborů po %d B, pořád dokola", *dir, *workers, *files, *size)

	var written atomic.Uint64
	var bytes atomic.Uint64

	var wg sync.WaitGroup
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			buf := make([]byte, *size)
			for i := 0; ; i++ {
				if _, err := rand.Read(buf); err != nil {
					log.Fatalf("worker %d: %v", w, err)
				}
				name := filepath.Join(*dir, fmt.Sprintf("data-%02d-%04d.bin", w, i%*files))
				if err := os.WriteFile(name, buf, 0o644); err != nil {
					log.Printf("worker %d: chyba zápisu %s: %v", w, name, err)
					time.Sleep(time.Second)
					continue
				}
				written.Add(1)
				bytes.Add(uint64(len(buf)))
			}
		}(w)
	}

	go func() {
		for range time.Tick(5 * time.Second) {
			log.Printf("zapsáno %d souborů, %.1f MB celkem", written.Load(), float64(bytes.Load())/1024/1024)
		}
	}()

	wg.Wait()
}
