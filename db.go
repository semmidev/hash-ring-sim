package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Product struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Category    string    `json:"category"`
	Price       float64   `json:"price"`
	Stock       int       `json:"stock"`
	Seller      string    `json:"seller"`
	Rating      float64   `json:"rating"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

func initDB(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS products (
			id          TEXT PRIMARY KEY,
			name        TEXT NOT NULL,
			category    TEXT NOT NULL,
			price       NUMERIC(12,2) NOT NULL,
			stock       INT NOT NULL DEFAULT 0,
			seller      TEXT NOT NULL,
			rating      NUMERIC(3,2) NOT NULL DEFAULT 0,
			description TEXT,
			created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);

		CREATE TABLE IF NOT EXISTS cache_events (
			id          BIGSERIAL PRIMARY KEY,
			event_type  TEXT NOT NULL,  -- HIT, MISS, SET, INVALIDATE, NODE_ADD, NODE_REMOVE
			product_id  TEXT,
			cache_node  TEXT,
			ring_pos    BIGINT,
			latency_ms  INT,
			created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);

		CREATE INDEX IF NOT EXISTS idx_cache_events_created_at ON cache_events(created_at DESC);
		CREATE INDEX IF NOT EXISTS idx_cache_events_type ON cache_events(event_type);
	`)
	return err
}

func seedProducts(ctx context.Context, pool *pgxpool.Pool) error {
	var count int
	err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM products").Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		log.Println("Products already seeded, skipping...")
		return nil
	}

	categories := []string{"Elektronik", "Fashion", "Makanan", "Olahraga", "Kecantikan", "Otomotif", "Buku", "Rumah Tangga"}
	sellers := []string{"TokoBagus", "ElektronikJaya", "FashionID", "WarungNusantara", "SportZone", "BeautyCorner", "AutoParts99", "BukuMurah"}
	products := []struct{ name, desc string }{
		{"iPhone 15 Pro Max 256GB", "Smartphone flagship Apple terbaru dengan chip A17 Pro"},
		{"Samsung Galaxy S24 Ultra", "Android flagship dengan S Pen dan kamera 200MP"},
		{"Batik Tulis Jogja Premium", "Batik tulis asli Yogyakarta motif parang"},
		{"Sepatu Lari Adidas Ultraboost", "Sepatu lari dengan teknologi Boost yang nyaman"},
		{"Kopi Toraja Arabica 500g", "Kopi single origin dari Toraja, full-washed"},
		{"Helm SNI Full Face KYT", "Helm full face berstandar SNI dengan ventilasi"},
		{"Laptop Asus ROG Strix G16", "Laptop gaming dengan RTX 4070 dan layar 165Hz"},
		{"Serum Vitamin C Wardah", "Serum brightening dengan 10% Vitamin C"},
		{"Novel Laskar Pelangi", "Novel karya Andrea Hirata, bestseller Indonesia"},
		{"Rice Cooker Miyako 1.8L", "Rice cooker dengan teknologi fuzzy logic"},
		{"Smartwatch Amazfit GTR4", "Smartwatch dengan GPS dan health monitoring"},
		{"Jaket Hoodie Unisex", "Hoodie tebal untuk cuaca dingin, material fleece"},
		{"Blender Philips HR2115", "Blender 600W dengan teknologi ProBlend"},
		{"Minyak Zaitun Bertolli 500ml", "Extra virgin olive oil imported dari Italia"},
		{"Raket Badminton Yonex", "Raket profesional untuk turnamen"},
		{"Lotion Vaseline Body Serum", "Body lotion dengan kandungan hyaluronic acid"},
		{"Buku Clean Code Robert Martin", "Panduan menulis kode yang bersih dan maintainable"},
		{"Ban Motor Michelin 90/90", "Ban tubeless berkualitas tinggi untuk motor matic"},
		{"Kulkas Samsung 2 Pintu 312L", "Kulkas hemat listrik dengan teknologi Digital Inverter"},
		{"Teh Hijau Sosro 500ml", "Minuman teh hijau siap minum tanpa pengawet"},
		{"Drone DJI Mini 4 Pro", "Drone lipat dengan kamera 4K dan obstacle sensing"},
		{"Celana Jeans Levi's 501", "Celana jeans original Levi's straight fit"},
		{"Protein Whey Optimum Nutrition", "Whey protein 24g per serving, rasa chocolate"},
		{"Lipstik Wardah Exclusif", "Lipstik tahan lama dengan formula moisturizing"},
		{"Manga One Piece Vol 1-10", "Kumpulan manga One Piece volume awal"},
		{"Kipas Angin Stand Panasonic", "Kipas angin berdiri dengan 5 kecepatan"},
		{"Oli Mesin Castrol 10W-40", "Oli mesin semi synthetic untuk mesin bensin"},
		{"Kamera Mirrorless Sony A7IV", "Kamera full frame 33MP untuk profesional"},
		{"Dompet Kulit Fossil Premium", "Dompet kulit asli dengan banyak slot kartu"},
		{"Suplemen Vitamin D3 1000IU", "Suplemen vitamin D3 untuk imunitas tubuh"},
	}

	rng := rand.New(rand.NewSource(42))
	for i, p := range products {
		id := fmt.Sprintf("PROD-%05d", i+1)
		cat := categories[rng.Intn(len(categories))]
		seller := sellers[rng.Intn(len(sellers))]
		price := float64(rng.Intn(9900000)+100000) / 100.0 * 100
		stock := rng.Intn(500) + 10
		rating := float64(rng.Intn(20)+30) / 10.0

		_, err := pool.Exec(ctx, `
			INSERT INTO products (id, name, category, price, stock, seller, rating, description)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (id) DO NOTHING
		`, id, p.name, cat, price, stock, seller, rating, p.desc)
		if err != nil {
			return fmt.Errorf("seeding product %s: %w", id, err)
		}
	}

	log.Printf("Seeded %d products successfully", len(products))
	return nil
}

func getProductFromDB(ctx context.Context, pool *pgxpool.Pool, productID string) (*Product, error) {
	// Simulate DB read latency
	time.Sleep(time.Duration(rand.Intn(20)+10) * time.Millisecond)

	row := pool.QueryRow(ctx, `
		SELECT id, name, category, price, stock, seller, rating, description, created_at
		FROM products WHERE id = $1
	`, productID)

	p := &Product{}
	err := row.Scan(&p.ID, &p.Name, &p.Category, &p.Price, &p.Stock, &p.Seller, &p.Rating, &p.Description, &p.CreatedAt)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func getAllProductIDs(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, "SELECT id FROM products ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func recordCacheEvent(ctx context.Context, pool *pgxpool.Pool, eventType, productID, cacheNode string, ringPos uint32, latencyMs int) {
	_, err := pool.Exec(ctx, `
		INSERT INTO cache_events (event_type, product_id, cache_node, ring_pos, latency_ms)
		VALUES ($1, $2, $3, $4, $5)
	`, eventType, productID, cacheNode, int64(ringPos), latencyMs)
	if err != nil {
		log.Printf("failed to record cache event: %v", err)
	}
}

type CacheEventStats struct {
	TotalRequests int64   `json:"total_requests"`
	CacheHits     int64   `json:"cache_hits"`
	CacheMisses   int64   `json:"cache_misses"`
	HitRatio      float64 `json:"hit_ratio"`
	AvgLatencyMs  float64 `json:"avg_latency_ms"`
	NodeEvents    []NodeEventStat `json:"node_events"`
}

type NodeEventStat struct {
	Node      string `json:"node"`
	HitCount  int64  `json:"hit_count"`
	MissCount int64  `json:"miss_count"`
}

func getCacheEventStats(ctx context.Context, pool *pgxpool.Pool) (*CacheEventStats, error) {
	stats := &CacheEventStats{}

	err := pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE event_type IN ('HIT','MISS')) as total,
			COUNT(*) FILTER (WHERE event_type = 'HIT') as hits,
			COUNT(*) FILTER (WHERE event_type = 'MISS') as misses,
			COALESCE(AVG(latency_ms) FILTER (WHERE latency_ms > 0), 0) as avg_latency
		FROM cache_events
		WHERE created_at > NOW() - INTERVAL '5 minutes'
	`).Scan(&stats.TotalRequests, &stats.CacheHits, &stats.CacheMisses, &stats.AvgLatencyMs)
	if err != nil {
		return nil, err
	}

	if stats.TotalRequests > 0 {
		stats.HitRatio = float64(stats.CacheHits) / float64(stats.TotalRequests) * 100
	}

	rows, err := pool.Query(ctx, `
		SELECT
			cache_node,
			COUNT(*) FILTER (WHERE event_type = 'HIT') as hits,
			COUNT(*) FILTER (WHERE event_type = 'MISS') as misses
		FROM cache_events
		WHERE event_type IN ('HIT','MISS')
			AND created_at > NOW() - INTERVAL '5 minutes'
			AND cache_node IS NOT NULL
		GROUP BY cache_node
		ORDER BY cache_node
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var ns NodeEventStat
		if err := rows.Scan(&ns.Node, &ns.HitCount, &ns.MissCount); err != nil {
			return nil, err
		}
		stats.NodeEvents = append(stats.NodeEvents, ns)
	}

	return stats, nil
}

func getRecentEvents(ctx context.Context, pool *pgxpool.Pool, limit int) ([]map[string]interface{}, error) {
	rows, err := pool.Query(ctx, `
		SELECT event_type, product_id, cache_node, ring_pos, latency_ms, created_at
		FROM cache_events
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []map[string]interface{}
	for rows.Next() {
		var eventType, productID, cacheNode string
		var ringPos int64
		var latencyMs int
		var createdAt time.Time
		if err := rows.Scan(&eventType, &productID, &cacheNode, &ringPos, &latencyMs, &createdAt); err != nil {
			return nil, err
		}
		events = append(events, map[string]interface{}{
			"event_type": eventType,
			"product_id": productID,
			"cache_node": cacheNode,
			"ring_pos":   ringPos,
			"latency_ms": latencyMs,
			"created_at": createdAt.Format(time.RFC3339),
		})
	}
	return events, nil
}
