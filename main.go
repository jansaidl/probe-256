package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sort"
	"syscall"
	"time"

	_ "github.com/lib/pq"
)

func main() {
	http.HandleFunc("/", Envs)
	http.HandleFunc("/headers", Headers)
	http.HandleFunc("/status", statusCheck)
	http.HandleFunc("/db-check", dbCheck)

	port := os.Getenv("MYPORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("Server running on http://localhost:%s\n", port)

	go func() {
		log.Fatal(http.ListenAndServe(":"+port, nil))
	}()
	term(func(ctx context.Context) {
		<-ctx.Done()
		fmt.Println("Shutting down... with exit code 1")
		os.Exit(1)
	})
}

func statusCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	statusString := "UP"
	_, err := os.Stat("/var/www/fail")
	if err == nil {
		w.WriteHeader(400)
		statusString = "DOWN"
	}
	status := map[string]string{"status": statusString}
	if err := json.NewEncoder(w).Encode(status); err != nil {
		slog.Error(err.Error())
	}
}

// dbCheck connects to PostgreSQL configured by the db_hostname, db_port,
// db_user, db_password and db_dbName environment variables and pings it.
func dbCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	respond := func(code int, body map[string]string) {
		w.WriteHeader(code)
		if err := json.NewEncoder(w).Encode(body); err != nil {
			slog.Error(err.Error())
		}
	}

	port := os.Getenv("db_port")
	if port == "" {
		port = "5432"
	}
	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(os.Getenv("db_user"), os.Getenv("db_password")),
		Host:     net.JoinHostPort(os.Getenv("db_hostname"), port),
		Path:     "/" + os.Getenv("db_dbName"),
		RawQuery: "sslmode=disable&connect_timeout=5",
	}

	db, err := sql.Open("postgres", dsn.String())
	if err != nil {
		respond(http.StatusInternalServerError, map[string]string{"status": "DOWN", "error": err.Error()})
		return
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var version string
	if err := db.QueryRowContext(ctx, "SELECT version()").Scan(&version); err != nil {
		slog.Error("db check failed", "error", err.Error())
		respond(http.StatusServiceUnavailable, map[string]string{"status": "DOWN", "error": err.Error()})
		return
	}
	respond(http.StatusOK, map[string]string{"status": "UP", "version": version})
}

func Envs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")

	fmt.Fprintf(w, "%s", os.Getenv("ZEROPS_Hostname"))

	//var keys []string
	//for _, k := range os.Environ() {
	//	parts := strings.SplitN(k, "=", 2)
	//	keys = append(keys, parts[0])
	//}
	//sort.Strings(keys)
	//for _, k := range keys {
	//	fmt.Fprintf(w, "%s: %s\n", k, os.Getenv(k))
	//}

}

func Headers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")

	var keys []string
	for k := range r.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(w, "%s: %s\n", k, r.Header[k])
	}

}

func term(callback func(ctx context.Context)) {
	cancelCtx, cancel := context.WithCancel(context.Background())
	go func() {
		interrupt := make(chan os.Signal, 1)
		signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)
		<-interrupt
		cancel()
	}()
	fmt.Println("Press Ctrl+C to exit...")
	callback(cancelCtx)
}
