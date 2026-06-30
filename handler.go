package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// GET /api/product/:id — fetch product with consistent hashing cache
func (app *App) handleGetProduct(w http.ResponseWriter, r *http.Request) {
	productID := chi.URLParam(r, "id")
	ctx := r.Context()
	start := time.Now()

	// Try cache first
	product, cacheNode, ringPos, hit := app.cache.Get(ctx, productID)
	latency := int(time.Since(start).Milliseconds())

	if hit {
		recordCacheEvent(ctx, app.db, "HIT", productID, cacheNode, ringPos, latency)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"source":     "CACHE",
			"cache_node": cacheNode,
			"ring_pos":   ringPos,
			"latency_ms": latency,
			"product":    product,
		})
		return
	}

	// Cache miss — fetch from DB
	product, err := getProductFromDB(ctx, app.db, productID)
	latency = int(time.Since(start).Milliseconds())
	if err != nil {
		recordCacheEvent(ctx, app.db, "MISS", productID, cacheNode, ringPos, latency)
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "product not found"})
		return
	}

	// Store in cache
	cacheNode, ringPos, err = app.cache.Set(ctx, product)
	if err != nil {
		app.log.Printf("cache set failed for %s: %v", productID, err)
	}

	recordCacheEvent(ctx, app.db, "MISS", productID, cacheNode, ringPos, latency)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"source":     "DATABASE",
		"cache_node": cacheNode,
		"ring_pos":   ringPos,
		"latency_ms": latency,
		"product":    product,
	})
}

// GET /api/products — list all products from DB
func (app *App) handleListProducts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := app.db.Query(ctx, `
		SELECT id, name, category, price, stock, seller, rating, created_at
		FROM products ORDER BY id
	`)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer rows.Close()

	var products []map[string]interface{}
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.Price, &p.Stock, &p.Seller, &p.Rating, &p.CreatedAt); err != nil {
			continue
		}
		// Which node would handle this product's cache?
		node, pos := app.ring.GetNode(p.ID)
		products = append(products, map[string]interface{}{
			"id":         p.ID,
			"name":       p.Name,
			"category":   p.Category,
			"price":      p.Price,
			"stock":      p.Stock,
			"seller":     p.Seller,
			"rating":     p.Rating,
			"cache_node": node,
			"ring_pos":   pos,
		})
	}
	writeJSON(w, http.StatusOK, products)
}

// POST /api/node/add — add a cache node to the ring
func (app *App) handleAddNode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NodeName string `json:"node_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.NodeName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "node_name required"})
		return
	}

	if err := app.cache.AddNode(body.NodeName); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}

	recordCacheEvent(r.Context(), app.db, "NODE_ADD", "", body.NodeName, 0, 0)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message":      fmt.Sprintf("Node %s added to ring", body.NodeName),
		"active_nodes": app.ring.GetNodes(),
		"distribution": app.ring.GetDistribution(),
	})
}

// POST /api/node/remove — remove a cache node from the ring
func (app *App) handleRemoveNode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NodeName string `json:"node_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.NodeName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "node_name required"})
		return
	}

	if err := app.cache.RemoveNode(body.NodeName); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}

	recordCacheEvent(r.Context(), app.db, "NODE_REMOVE", "", body.NodeName, 0, 0)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message":      fmt.Sprintf("Node %s removed from ring", body.NodeName),
		"active_nodes": app.ring.GetNodes(),
		"distribution": app.ring.GetDistribution(),
	})
}

// GET /api/ring — current ring state
func (app *App) handleGetRing(w http.ResponseWriter, r *http.Request) {
	nodes := app.ring.GetNodes()
	dist := app.ring.GetDistribution()
	totalVnodes := 0
	for _, count := range dist {
		totalVnodes += count
	}

	// Assign stable colors
	nodeColors := map[string]string{
		"cache-node-1": "#FF6B6B",
		"cache-node-2": "#4ECDC4",
		"cache-node-3": "#FFE66D",
		"cache-node-4": "#A29BFE",
		"cache-node-5": "#FD79A8",
	}

	nodeInfo := make([]map[string]interface{}, 0, len(nodes))
	for _, name := range nodes {
		vnodes := dist[name]
		percentage := 0.0
		if totalVnodes > 0 {
			percentage = float64(vnodes) / float64(totalVnodes) * 100
		}
		nodeInfo = append(nodeInfo, map[string]interface{}{
			"name":             name,
			"virtual_nodes":    vnodes,
			"load_percentage":  fmt.Sprintf("%.1f%%", percentage),
			"color":            nodeColors[name],
		})
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"node_count":    len(nodes),
		"virtual_nodes": 150,
		"total_vnodes":  totalVnodes,
		"nodes":         nodeInfo,
		"ring_points":   app.ring.GetRingSnapshot(),
		"distribution":  dist,
	})
}

// GET /api/stats — cache statistics
func (app *App) handleGetStats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	stats, err := getCacheEventStats(ctx, app.db)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	nodeStats := app.cache.GetNodeStats(ctx)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"event_stats": stats,
		"node_stats":  nodeStats,
		"ring": map[string]interface{}{
			"nodes":        app.ring.GetNodes(),
			"node_count":   app.ring.GetNodeCount(),
			"distribution": app.ring.GetDistribution(),
		},
	})
}

// GET /api/events — recent cache events
func (app *App) handleGetEvents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	events, err := getRecentEvents(ctx, app.db, 50)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if events == nil {
		events = []map[string]interface{}{}
	}
	writeJSON(w, http.StatusOK, events)
}

// POST /api/simulate — bulk simulate random product requests
func (app *App) handleSimulate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Count int `json:"count"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	if body.Count <= 0 || body.Count > 200 {
		body.Count = 50
	}

	ctx := r.Context()
	productIDs, err := getAllProductIDs(ctx, app.db)
	if err != nil || len(productIDs) == 0 {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "no products found"})
		return
	}

	hits, misses := 0, 0
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	for i := 0; i < body.Count; i++ {
		productID := productIDs[rng.Intn(len(productIDs))]
		start := time.Now()

		product, cacheNode, ringPos, hit := app.cache.Get(ctx, productID)
		if hit {
			hits++
			latency := int(time.Since(start).Milliseconds())
			recordCacheEvent(ctx, app.db, "HIT", productID, cacheNode, ringPos, latency)
		} else {
			product, err = getProductFromDB(ctx, app.db, productID)
			latency := int(time.Since(start).Milliseconds())
			if err == nil {
				cacheNode, ringPos, _ = app.cache.Set(ctx, product)
			}
			recordCacheEvent(ctx, app.db, "MISS", productID, cacheNode, ringPos, latency)
			misses++
		}
	}

	hitRatio := 0.0
	if body.Count > 0 {
		hitRatio = float64(hits) / float64(body.Count) * 100
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"simulated":  body.Count,
		"cache_hits": hits,
		"cache_misses": misses,
		"hit_ratio":  fmt.Sprintf("%.1f%%", hitRatio),
	})
}

// GET /api/lookup/:id — show which node a product would hash to
func (app *App) handleLookup(w http.ResponseWriter, r *http.Request) {
	productID := chi.URLParam(r, "id")
	node, pos := app.ring.GetNode(productID)

	nodeColors := map[string]string{
		"cache-node-1": "#FF6B6B",
		"cache-node-2": "#4ECDC4",
		"cache-node-3": "#FFE66D",
		"cache-node-4": "#A29BFE",
		"cache-node-5": "#FD79A8",
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"product_id": productID,
		"ring_pos":   pos,
		"ring_pos_pct": fmt.Sprintf("%.2f%%", float64(pos)/float64(^uint32(0))*100),
		"target_node": node,
		"node_color":  nodeColors[node],
	})
}

// GET /api/nodes — list available node names
func (app *App) handleListAvailableNodes(w http.ResponseWriter, r *http.Request) {
	allNodes := []string{"cache-node-1", "cache-node-2", "cache-node-3", "cache-node-4", "cache-node-5"}
	activeNodes := app.cache.GetActiveNodeNames()
	activeSet := make(map[string]bool)
	for _, n := range activeNodes {
		activeSet[n] = true
	}

	type NodeStatus struct {
		Name   string `json:"name"`
		Active bool   `json:"active"`
		Color  string `json:"color"`
	}

	colors := map[string]string{
		"cache-node-1": "#FF6B6B",
		"cache-node-2": "#4ECDC4",
		"cache-node-3": "#FFE66D",
		"cache-node-4": "#A29BFE",
		"cache-node-5": "#FD79A8",
	}

	var statuses []NodeStatus
	for _, name := range allNodes {
		statuses = append(statuses, NodeStatus{
			Name:   name,
			Active: activeSet[name],
			Color:  colors[name],
		})
	}

	writeJSON(w, http.StatusOK, statuses)
}

// GET /api/product-distribution — show product-to-node mapping
func (app *App) handleProductDistribution(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	productIDs, err := getAllProductIDs(ctx, app.db)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	nodeColors := map[string]string{
		"cache-node-1": "#FF6B6B",
		"cache-node-2": "#4ECDC4",
		"cache-node-3": "#FFE66D",
		"cache-node-4": "#A29BFE",
		"cache-node-5": "#FD79A8",
	}

	type ProductNode struct {
		ProductID string `json:"product_id"`
		Node      string `json:"node"`
		RingPos   uint32 `json:"ring_pos"`
		Color     string `json:"color"`
	}

	nodeBuckets := make(map[string][]ProductNode)
	for _, id := range productIDs {
		node, pos := app.ring.GetNode(id)
		pn := ProductNode{
			ProductID: id,
			Node:      node,
			RingPos:   pos,
			Color:     nodeColors[node],
		}
		nodeBuckets[node] = append(nodeBuckets[node], pn)
	}

	// Sort each bucket by ring position
	for node := range nodeBuckets {
		bucket := nodeBuckets[node]
		sort.Slice(bucket, func(i, j int) bool {
			return bucket[i].RingPos < bucket[j].RingPos
		})
		nodeBuckets[node] = bucket
	}

	summary := make([]map[string]interface{}, 0)
	for node, products := range nodeBuckets {
		summary = append(summary, map[string]interface{}{
			"node":          node,
			"product_count": len(products),
			"products":      products,
			"color":         nodeColors[node],
		})
	}
	sort.Slice(summary, func(i, j int) bool {
		return strings.Compare(summary[i]["node"].(string), summary[j]["node"].(string)) < 0
	})

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"total_products": len(productIDs),
		"node_count":     app.ring.GetNodeCount(),
		"buckets":        summary,
	})
}
