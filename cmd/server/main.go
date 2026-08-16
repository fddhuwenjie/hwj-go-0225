package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/huwenjie/hwj-go-0225/internal/dispatch"
)

func main() {
	address := os.Getenv("LISTEN_ADDR")
	if address == "" {
		address = ":8080"
	}
	server := &http.Server{
		Addr:              address,
		Handler:           dispatch.NewHTTPHandler(dispatch.NewService(nil)),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("现场工单派发服务监听 %s", address)
	log.Fatal(server.ListenAndServe())
}
