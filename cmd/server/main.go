package main

import (
	"log"
	"net/http"
	"os"

	"underwater-conservation/internal/httpapi"
	"underwater-conservation/internal/service"
	"underwater-conservation/internal/store"
)

func main() {
	memStore := store.NewMemoryStore()
	svc := service.New(memStore)
	handler := httpapi.NewHandler(svc)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	log.Printf("水下考古器物保管服务启动，监听 %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
