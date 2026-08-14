package main

import (
	"github.com/fddhuwenjie/hwj-go-0006/quota"
	"log"
	"net/http"
	"os"
)

func main() {
	addr := os.Getenv("QUOTA_LEDGER_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	log.Printf("quota ledger listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, quota.NewServer(quota.NewService())))
}
