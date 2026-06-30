package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const cacheTTL = 5 * time.Minute

// CacheNode represents a Redis cache node
type CacheNode struct {
	Name   string
	Client *redis.Client
}

// CacheManager manages multiple Redis nodes with consistent hashing
type CacheManager struct {
	mu        sync.RWMutex
	ring      *HashRing
	nodes     map[string]*CacheNode
	redisAddr string // single Redis, using DB index to simulate multiple nodes
}

func NewCacheManager(ring *HashRing, redisAddr string) *CacheManager {
	return &CacheManager{
		ring:      ring,
		nodes:     make(map[string]*CacheNode),
		redisAddr: redisAddr,
	}
}

// nodeNameToDBIndex maps node names to Redis DB indices (0–15)
func nodeNameToDBIndex(name string) int {
	switch name {
	case "cache-node-1":
		return 1
	case "cache-node-2":
		return 2
	case "cache-node-3":
		return 3
	case "cache-node-4":
		return 4
	case "cache-node-5":
		return 5
	default:
		return 0
	}
}

func (cm *CacheManager) AddNode(nodeName string) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if _, exists := cm.nodes[nodeName]; exists {
		return fmt.Errorf("node %s already exists", nodeName)
	}

	dbIdx := nodeNameToDBIndex(nodeName)
	client := redis.NewClient(&redis.Options{
		Addr: cm.redisAddr,
		DB:   dbIdx,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		client.Close()
		return fmt.Errorf("failed to ping Redis for node %s: %w", nodeName, err)
	}

	cm.nodes[nodeName] = &CacheNode{Name: nodeName, Client: client}
	cm.ring.AddNode(nodeName)
	log.Printf("[CacheManager] Node added: %s (Redis DB %d)", nodeName, dbIdx)
	return nil
}

func (cm *CacheManager) RemoveNode(nodeName string) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	node, exists := cm.nodes[nodeName]
	if !exists {
		return fmt.Errorf("node %s not found", nodeName)
	}

	// Flush cache for this node before removing
	ctx := context.Background()
	if err := node.Client.FlushDB(ctx).Err(); err != nil {
		log.Printf("[CacheManager] Warning: failed to flush node %s: %v", nodeName, err)
	}

	node.Client.Close()
	delete(cm.nodes, nodeName)
	cm.ring.RemoveNode(nodeName)
	log.Printf("[CacheManager] Node removed: %s", nodeName)
	return nil
}

func (cm *CacheManager) Get(ctx context.Context, productID string) (*Product, string, uint32, bool) {
	targetNode, ringPos := cm.ring.GetNode(productID)
	if targetNode == "" {
		return nil, "", 0, false
	}

	cm.mu.RLock()
	node, exists := cm.nodes[targetNode]
	cm.mu.RUnlock()

	if !exists {
		return nil, targetNode, ringPos, false
	}

	val, err := node.Client.Get(ctx, productCacheKey(productID)).Result()
	if err != nil {
		return nil, targetNode, ringPos, false
	}

	var p Product
	if err := json.Unmarshal([]byte(val), &p); err != nil {
		return nil, targetNode, ringPos, false
	}

	return &p, targetNode, ringPos, true
}

func (cm *CacheManager) Set(ctx context.Context, product *Product) (string, uint32, error) {
	targetNode, ringPos := cm.ring.GetNode(product.ID)
	if targetNode == "" {
		return "", 0, fmt.Errorf("no cache node available")
	}

	cm.mu.RLock()
	node, exists := cm.nodes[targetNode]
	cm.mu.RUnlock()

	if !exists {
		return targetNode, ringPos, fmt.Errorf("node %s not connected", targetNode)
	}

	data, err := json.Marshal(product)
	if err != nil {
		return targetNode, ringPos, err
	}

	return targetNode, ringPos, node.Client.Set(ctx, productCacheKey(product.ID), data, cacheTTL).Err()
}

func (cm *CacheManager) Delete(ctx context.Context, productID string) (string, uint32, error) {
	targetNode, ringPos := cm.ring.GetNode(productID)
	if targetNode == "" {
		return "", 0, fmt.Errorf("no cache node available")
	}

	cm.mu.RLock()
	node, exists := cm.nodes[targetNode]
	cm.mu.RUnlock()

	if !exists {
		return targetNode, ringPos, fmt.Errorf("node %s not connected", targetNode)
	}

	return targetNode, ringPos, node.Client.Del(ctx, productCacheKey(productID)).Err()
}

func (cm *CacheManager) GetNodeStats(ctx context.Context) []NodeCacheStats {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	var stats []NodeCacheStats
	for name, node := range cm.nodes {
		size, _ := node.Client.DBSize(ctx).Result()
		memInfo, _ := node.Client.Info(ctx, "memory").Result()
		stats = append(stats, NodeCacheStats{
			NodeName:  name,
			KeyCount:  size,
			MemoryInfo: memInfo,
		})
	}
	return stats
}

func (cm *CacheManager) GetActiveNodeNames() []string {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	names := make([]string, 0, len(cm.nodes))
	for name := range cm.nodes {
		names = append(names, name)
	}
	return names
}

type NodeCacheStats struct {
	NodeName   string `json:"node_name"`
	KeyCount   int64  `json:"key_count"`
	MemoryInfo string `json:"memory_info"`
}

func productCacheKey(productID string) string {
	return fmt.Sprintf("product:%s", productID)
}
