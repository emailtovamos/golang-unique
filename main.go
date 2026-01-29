// The unique package (Go 1.23+) provides string interning via canonical values.

// In plain terms: when you store the same string many times, Go normally keeps
// separate copies in memory. "Interning" means storing only one copy (the
// canonical value) and giving you a small token (Handle) that points to it.
// This is safe because handles are read-only — you cannot mutate the stored
// value, only retrieve a copy via .Value(). Strings in Go are immutable anyway.
//
// Quick API reference:
//   h := unique.Make("hello")   // intern a value, get a Handle[string]
//   h.Value()                   // retrieve the original string → "hello"
//   h1 == h2                    // O(1) pointer comparison, no matter the string length
//
// unique.Make(value) returns a Handle[T] — a lightweight, pointer-sized token
// that represents the value. If two values are equal, their handles are identical,
// meaning handle comparison is O(1) regardless of the string length.
//
// Use it when you have many repeated string values used as map keys, in sets,
// or compared frequently — e.g. cities, status codes, tags, hostnames in logs.
// The tradeoff: there is a one-time cost to intern each distinct value.

package main

import (
	"fmt"
	"strings"
	"time"
	"unique"
)

func main() {
	const (
		K    = 500       // distinct keys
		SIZE = 512       // bytes per string
		OPS  = 1_000_000 // lookups
	)

	// Build long, realistic keys
	keys := make([]string, K)
	for i := range keys {
		keys[i] = fmt.Sprintf("key-%04d-%s", i, strings.Repeat("x", SIZE))
	}

	// --- string map lookups ---
	strMap := make(map[string]int, K)
	for i, k := range keys {
		strMap[k] = i
	}

	// Each lookup hashes the full 512-byte string to find the bucket.
	// That's O(len(string)) per lookup — expensive when done repeatedly.
	start := time.Now()
	for i := 0; i < OPS; i++ {
		_ = strMap[keys[i%K]]
	}
	strDur := time.Since(start)

	// --- handle map lookups ---
	// unique.Make(k) interns the string and returns a unique.Handle[string],
	// a pointer-sized token that represents the value. Equal strings
	// always produce the same handle, so we can use it as a cheap map key.
	// "Interning" = storing only one copy (the canonical value) and giving you a small token (Handle) that points to it.
	handles := make([]unique.Handle[string], K)
	for i, k := range keys {
		handles[i] = unique.Make(k)
	}

	handleMap := make(map[unique.Handle[string]]int, K)
	for i, h := range handles {
		handleMap[h] = i
	}

	// Handle is pointer-sized, so hashing it is O(1) — no matter
	// how long the original string was. This is where the speedup comes from.
	start = time.Now()
	for i := 0; i < OPS; i++ {
		_ = handleMap[handles[i%K]]
	}
	handleDur := time.Since(start)

	// --- results ---
	fmt.Printf("string map:  %v for %d lookups\n", strDur, OPS)
	fmt.Printf("handle map:  %v for %d lookups\n", handleDur, OPS)
	fmt.Printf("speedup:     %.1fx\n", float64(strDur)/float64(handleDur))
}

// ========================================================================
// Why is a Handle-keyed map faster?
//
// In any map, we hash the key to find where the value is stored.
// The problem: keys can be arbitrarily long strings, and hashing them
// takes O(len(key)) every single time we do a lookup.
//
// The idea: instead of hashing the key directly, we first establish a
// correspondence between the key and a Handle — a fixed-size pointer
// to the key. Then we hash the handle instead of the key itself.
//
//   Normal map (string key):
//
//     ┌──────────────────────────┐
//     │ "some-very-long-key..."  │──hash all N bytes──→ bucket ──→ value
//     └──────────────────────────┘
//
//   Handle map:
//
//     ┌──────────────────────────┐    unique.Make()    ┌────────────┐
//     │ "some-very-long-key..."  │──────────────────→  │ Handle 0xA │
//     │          0xA             │   (one-time cost)   └─────┬──────┘
//     └──────────────────────────┘                           │
//                                                            │
//                                                   hash 8 bytes only
//                                                            │
//                                                            ▼
//                                                      bucket ──→ value
//
// The one-time cost is calling unique.Make() to intern the string
// (i.e. store a single canonical copy and get back a handle pointing to it).
// After that, every map lookup only hashes 8 bytes — no matter how
// long the original string was.
//
// Note: this benchmark demonstrates the LOOKUP SPEED benefit.
// unique also has a MEMORY benefit when you have many duplicate strings.
//
// Example: imagine processing HTTP access logs where each row has a city:
//
//   { path: "/api/users",  city: "San Francisco" }
//   { path: "/api/orders", city: "Tokyo" }
//   { path: "/api/users",  city: "San Francisco" }  ← same city again
//   { path: "/api/health", city: "Berlin" }
//   { path: "/api/orders", city: "San Francisco" }  ← and again
//   ... 80,000 rows total
//
// 80,000 rows but only 200 distinct cities, each ~256 bytes.
//
//   Without interning:
//     80,000 × 256 bytes = 20,480,000 bytes (~19.5 MiB)
//     (every entry holds its own copy of the string)
//
//   With interning:
//     200 × 256 bytes    =     51,200 bytes  (intern table, one copy each)
//   + 80,000 × 8 bytes   =    640,000 bytes  (handles, pointer-sized)
//                         =    691,200 bytes  (~675 KiB)
//
//   Savings: ~96.6% less memory
//
// The tradeoff: if you have very few duplicates, interning adds overhead
// (the intern table + handles) with little benefit.
// ========================================================================
