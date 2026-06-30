# Consistent Hashing Simulator

Simulasi real-world Consistent Hashing untuk sistem cache produk e-commerce (studi kasus: katalog produk ala Tokopedia/Shopee).

## Stack

| Layer     | Tech                                  |
|-----------|---------------------------------------|
| Backend   | Go 1.22 · Chi router · flat structure |
| Database  | PostgreSQL 16 — produk & event log    |
| Cache     | Redis 7 — 5 DB index = 5 cache nodes  |
| Frontend  | Vanilla JS + Canvas API               |
| Container | Docker + Docker Compose               |

## Studi Kasus

Sistem ini mensimulasikan **cache layer untuk Product Detail Page** (PDP) di platform e-commerce.

- **30 produk** (Elektronik, Fashion, Makanan, dll.) disimpan di PostgreSQL
- **Consistent Hash Ring** dengan **150 virtual nodes** mendistribusikan cache ke Redis nodes
- Setiap product lookup dicek ke cache terlebih dahulu; miss → fetch DB → simpan ke cache
- **Node scale-up/down** mendemonstrasikan bahwa hanya sebagian kecil key yang berpindah node

## Jalankan

```bash
docker compose up --build
```

Buka browser: **http://localhost:8080**

## Arsitektur File

```
consistent-hashing-sim/
├── main.go            — App entrypoint, router, server
├── hash_ring.go       — Consistent hash ring (SHA-256 + virtual nodes)
├── cache_manager.go   — Redis multi-node cache manager
├── db.go              — PostgreSQL schema, seed, queries, event log
├── handler.go         — HTTP handlers (product, ring, stats, simulate)
├── static/
│   ├── index.html     — Dashboard SPA
│   ├── css/style.css  — Brutalist dark theme
│   └── js/app.js      — Canvas ring visualizer + live event log
├── Dockerfile
├── docker-compose.yml
└── go.mod
```

## API Endpoints

| Method | Path                      | Keterangan                                 |
|--------|---------------------------|--------------------------------------------|
| GET    | `/api/products`           | Semua produk + assigned cache node         |
| GET    | `/api/product/:id`        | Fetch produk (cache-first)                 |
| GET    | `/api/ring`               | State ring, distribusi virtual nodes       |
| GET    | `/api/stats`              | Hit/miss ratio 5 menit terakhir            |
| GET    | `/api/events`             | 50 event cache terbaru                     |
| GET    | `/api/lookup/:id`         | Ring position untuk product ID tertentu    |
| GET    | `/api/nodes`              | Status semua node (active/inactive)        |
| GET    | `/api/product-distribution` | Mapping produk → node                   |
| POST   | `/api/node/add`           | Tambah cache node ke ring                  |
| POST   | `/api/node/remove`        | Hapus cache node dari ring                 |
| POST   | `/api/simulate`           | Bulk simulate random product requests      |

## Consistent Hashing — Cara Kerja

### Virtual Nodes (150 per node)
Setiap cache node ditempatkan di 150 titik virtual pada ring (0–2³²). Ini memastikan distribusi beban yang merata.

### Scale-Up
Saat node baru ditambahkan, hanya produk yang berada di segmen ring antara node sebelumnya dan node baru yang berpindah. Produk lain tidak terpengaruh (cache tidak di-invalidate).

### Scale-Down / Node Crash
Saat node dihapus, produk yang ditangani node tersebut dialihkan ke node berikutnya searah jarum jam. Cache node lain tetap valid.

### Mengapa Tidak Modulo?
Dengan 3 node → 4 node menggunakan modulo hashing, ~75% key berpindah node.
Dengan consistent hashing, hanya ~25% key yang berpindah.

## Demo Workflow

1. Buka dashboard → amati 3 node aktif (cache-node-1, 2, 3)
2. Klik **▶ Jalankan Simulasi** 100 request → lihat hit ratio naik
3. Klik **+** di node baru (misal cache-node-4) → amati ring berubah
4. Simulasi lagi → amati produk mana yang berpindah node di Product Distribution
5. Hapus node 2 → simulasi → amati cache miss spike lalu recovery
