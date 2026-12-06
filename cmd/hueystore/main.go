package main

import (
	"flag"
	"log"

	"github.com/coleifer/hueystore/server"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:6377", "listen address")
	flag.Parse()

	log.Printf("listening on %s", *addr)
	log.Fatal(server.New().ListenAndServe(*addr))
}
