package main

import (
	"context"
	"log"

	"github.com/gin-gonic/gin"

	"pharmacy/internal/config"
	"pharmacy/internal/database"
	"pharmacy/internal/handler"
	"pharmacy/internal/middleware"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	client, err := database.Connect(context.Background(), cfg.MongoURI)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer client.Disconnect(context.Background())
	log.Println("connected to MongoDB")

	// GIN_MODE comes from .env; Gin reads it from the environment.
	r := gin.New()
	r.Use(gin.Logger(), handler.Recovery(), middleware.CORS(cfg.FrontendURL))

	if err := r.SetTrustedProxies(nil); err != nil {
		log.Fatalf("trusted proxies: %v", err)
	}
	r.NoRoute(handler.NoRoute)
	r.NoMethod(handler.NoMethod)
	r.HandleMethodNotAllowed = true

	r.GET("/health", handler.NewHealthHandler(client).Check)

	log.Printf("API listening on :%s", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("server: %v", err)
	}
}
