package main

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
	"sync"
)

const defaultVirtualNodes = 150

type HashRing struct {
	mu           sync.RWMutex
	virtualNodes int
	ring         map[uint32]string // hash position -> node name
	sortedKeys   []uint32
	nodes        map[string]bool
}

func NewHashRing(virtualNodes int) *HashRing {
	if virtualNodes <= 0 {
		virtualNodes = defaultVirtualNodes
	}
	return &HashRing{
		virtualNodes: virtualNodes,
		ring:         make(map[uint32]string),
		nodes:        make(map[string]bool),
	}
}

func (h *HashRing) hashKey(key string) uint32 {
	digest := sha256.Sum256([]byte(key))
	return binary.BigEndian.Uint32(digest[:4])
}

func (h *HashRing) virtualKey(node string, index int) string {
	return fmt.Sprintf("%s#vnode-%d", node, index)
}

func (h *HashRing) AddNode(node string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.nodes[node] {
		return
	}

	h.nodes[node] = true
	for i := 0; i < h.virtualNodes; i++ {
		vkey := h.virtualKey(node, i)
		pos := h.hashKey(vkey)
		h.ring[pos] = node
		h.sortedKeys = append(h.sortedKeys, pos)
	}
	sort.Slice(h.sortedKeys, func(i, j int) bool {
		return h.sortedKeys[i] < h.sortedKeys[j]
	})
}

func (h *HashRing) RemoveNode(node string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if !h.nodes[node] {
		return
	}

	delete(h.nodes, node)
	for i := 0; i < h.virtualNodes; i++ {
		vkey := h.virtualKey(node, i)
		pos := h.hashKey(vkey)
		delete(h.ring, pos)
	}

	// Rebuild sorted keys
	h.sortedKeys = h.sortedKeys[:0]
	for pos := range h.ring {
		h.sortedKeys = append(h.sortedKeys, pos)
	}
	sort.Slice(h.sortedKeys, func(i, j int) bool {
		return h.sortedKeys[i] < h.sortedKeys[j]
	})
}

func (h *HashRing) GetNode(key string) (string, uint32) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if len(h.sortedKeys) == 0 {
		return "", 0
	}

	pos := h.hashKey(key)

	// Binary search for first key >= pos (clockwise traversal)
	idx := sort.Search(len(h.sortedKeys), func(i int) bool {
		return h.sortedKeys[i] >= pos
	})

	// Wrap around to first node if we passed the last one
	if idx == len(h.sortedKeys) {
		idx = 0
	}

	targetPos := h.sortedKeys[idx]
	return h.ring[targetPos], pos
}

func (h *HashRing) GetNodes() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	nodes := make([]string, 0, len(h.nodes))
	for node := range h.nodes {
		nodes = append(nodes, node)
	}
	sort.Strings(nodes)
	return nodes
}

func (h *HashRing) GetNodeCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.nodes)
}

// GetRingSnapshot returns a snapshot of the ring for visualization
// Returns sorted list of (position, node) tuples sampled evenly
func (h *HashRing) GetRingSnapshot() []RingPoint {
	h.mu.RLock()
	defer h.mu.RUnlock()

	points := make([]RingPoint, 0, len(h.sortedKeys))
	for _, pos := range h.sortedKeys {
		points = append(points, RingPoint{
			Position: pos,
			Node:     h.ring[pos],
		})
	}
	return points
}

// GetDistribution returns how many virtual nodes each real node owns
func (h *HashRing) GetDistribution() map[string]int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	dist := make(map[string]int)
	for _, node := range h.ring {
		dist[node]++
	}
	return dist
}

type RingPoint struct {
	Position uint32 `json:"position"`
	Node     string `json:"node"`
}
