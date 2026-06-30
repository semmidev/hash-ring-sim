package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	db    *pgxpool.Pool
	ring  *HashRing
	cache *CacheManager
	log   *log.Logger
}

func main() {
	logger := log.New(os.Stdout, "[HASHRING] ", log.LstdFlags)

	// Config from env
	dbURL := getEnv("DATABASE_URL", "postgres://hashring:hashring@localhost:5432/hashring?sslmode=disable")
	redisAddr := getEnv("REDIS_ADDR", "localhost:6379")
	port := getEnv("PORT", "8080")

	// Connect to PostgreSQL
	ctx := context.Background()
	var pool *pgxpool.Pool
	var err error
	for i := 0; i < 10; i++ {
		pool, err = pgxpool.New(ctx, dbURL)
		if err == nil {
			if err = pool.Ping(ctx); err == nil {
				break
			}
		}
		logger.Printf("Waiting for PostgreSQL... attempt %d/10", i+1)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		logger.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}
	defer pool.Close()
	logger.Println("Connected to PostgreSQL")

	// Init DB schema and seed data
	if err := initDB(ctx, pool); err != nil {
		logger.Fatalf("Failed to init DB: %v", err)
	}
	if err := seedProducts(ctx, pool); err != nil {
		logger.Fatalf("Failed to seed products: %v", err)
	}

	// Init consistent hash ring
	ring := NewHashRing(150)

	// Init cache manager
	cacheManager := NewCacheManager(ring, redisAddr)

	// Start with 3 default cache nodes
	defaultNodes := []string{"cache-node-1", "cache-node-2", "cache-node-3"}
	for _, nodeName := range defaultNodes {
		if err := cacheManager.AddNode(nodeName); err != nil {
			logger.Fatalf("Failed to add initial cache node %s: %v", nodeName, err)
		}
	}
	logger.Printf("Initialized ring with %d nodes", ring.GetNodeCount())

	app := &App{
		db:    pool,
		ring:  ring,
		cache: cacheManager,
		log:   logger,
	}

	// Router
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(corsMiddleware)

	// Static files
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("./static"))))
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./static/index.html")
	})

	// API routes
	r.Route("/api", func(r chi.Router) {
		r.Get("/product/{id}", app.handleGetProduct)
		r.Get("/products", app.handleListProducts)
		r.Get("/ring", app.handleGetRing)
		r.Get("/stats", app.handleGetStats)
		r.Get("/events", app.handleGetEvents)
		r.Get("/lookup/{id}", app.handleLookup)
		r.Get("/nodes", app.handleListAvailableNodes)
		r.Get("/product-distribution", app.handleProductDistribution)
		r.Post("/node/add", app.handleAddNode)
		r.Post("/node/remove", app.handleRemoveNode)
		r.Post("/simulate", app.handleSimulate)
	})

	addr := fmt.Sprintf(":%s", port)
	logger.Printf("Server starting on %s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		logger.Fatalf("Server failed: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
