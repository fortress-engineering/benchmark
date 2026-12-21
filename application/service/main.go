// Order service is the common transport and storage adapter for trusted
// qualification binaries. Do not run untrusted submissions on the host.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
)

var validKey = regexp.MustCompile("^[A-Za-z0-9_-]{1,96}$")

func (s *service) submit(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	var compact bytes.Buffer
	if err != nil || !validKey.MatchString(key) || json.Compact(&compact, body) != nil || compact.Bytes()[0] != '{' {
		http.Error(w, "invalid request", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	reply, err := s.transact(ctx, key, compact.Bytes())
	if errors.Is(err, errConflict) {
		http.Error(w, "request key conflict", 409)
		return
	}
	if err != nil {
		log.Printf("transaction failed: %v", err)
		http.Error(w, "transaction unavailable", 503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(reply)
}

func main() {
	if len(os.Args) != 3 || os.Getenv("ORDER_DB") == "" {
		log.Fatal("set ORDER_DB and supply profile executable and listen address")
	}
	s := service{url: os.Getenv("ORDER_DB"), profile: os.Args[1], gate: make(chan struct{}, 1)}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := pgx.Connect(ctx, s.url)
	if err != nil {
		log.Fatal(err)
	}
	if _, err = db.Exec(ctx, schema); err != nil {
		log.Fatal(err)
	}
	_ = db.Close(ctx)
	listener, err := net.Listen("tcp", os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/commands", s.submit)
	server := http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 45 * time.Second}
	fmt.Println(listener.Addr())
	log.Fatal(server.Serve(listener))
}
