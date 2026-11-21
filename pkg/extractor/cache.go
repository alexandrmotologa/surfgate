package extractor

import (
	"container/list"
	"sync"
	"time"
)

// CacheStats tracks document cache efficiency and memory utilization.
type CacheStats struct {
	Hits       int64 `json:"hits"`
	Misses     int64 `json:"misses"`
	Evictions  int64 `json:"evictions"`
	ItemCount  int   `json:"item_count"`
	MaxItems   int   `json:"max_items"`
	MemoryBytes int64 `json:"memory_bytes"`
}

type cacheEntry struct {
	key       string
	doc       *CleanDocument
	expiresAt time.Time
	byteSize  int64
}

// DocumentCache is a thread-safe LRU cache with TTL eviction.
type DocumentCache struct {
	mu          sync.RWMutex
	maxEntries  int
	defaultTTL  time.Duration
	items       map[string]*list.Element
	evictList   *list.List
	stats       CacheStats
	currentSize int64
}

// NewDocumentCache constructs an in-memory document cache.
func NewDocumentCache(maxEntries int, ttl time.Duration) *DocumentCache {
	if maxEntries <= 0 {
		maxEntries = 1000
	}
	if ttl <= 0 {
		ttl = 6 * time.Hour
	}
	return &DocumentCache{
		maxEntries: maxEntries,
		defaultTTL: ttl,
		items:      make(map[string]*list.Element),
		evictList:  list.New(),
		stats: CacheStats{
			MaxItems: maxEntries,
		},
	}
}

// Get retrieves a document from cache if present and not expired.
func (c *DocumentCache) Get(key string) (*CleanDocument, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, exists := c.items[key]
	if !exists {
		c.stats.Misses++
		return nil, false
	}

	entry := elem.Value.(*cacheEntry)
	if time.Now().After(entry.expiresAt) {
		// Expired
		c.evictElement(elem)
		c.stats.Misses++
		return nil, false
	}

	c.evictList.MoveToFront(elem)
	c.stats.Hits++
	return entry.doc, true
}

// Set stores a document in the LRU cache with default TTL.
func (c *DocumentCache) Set(key string, doc *CleanDocument) {
	c.SetWithTTL(key, doc, c.defaultTTL)
}

// SetWithTTL stores a document with custom TTL.
func (c *DocumentCache) SetWithTTL(key string, doc *CleanDocument, ttl time.Duration) {
	if doc == nil {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	itemBytes := int64(len(doc.Markdown) + len(doc.Title) + len(doc.URL) + 256)

	if elem, exists := c.items[key]; exists {
		entry := elem.Value.(*cacheEntry)
		c.currentSize -= entry.byteSize
		entry.doc = doc
		entry.expiresAt = time.Now().Add(ttl)
		entry.byteSize = itemBytes
		c.currentSize += itemBytes
		c.evictList.MoveToFront(elem)
		return
	}

	// Evict oldest if capacity exceeded
	for len(c.items) >= c.maxEntries && c.evictList.Len() > 0 {
		oldest := c.evictList.Back()
		if oldest != nil {
			c.evictElement(oldest)
			c.stats.Evictions++
		}
	}

	entry := &cacheEntry{
		key:       key,
		doc:       doc,
		expiresAt: time.Now().Add(ttl),
		byteSize:  itemBytes,
	}

	elem := c.evictList.PushFront(entry)
	c.items[key] = elem
	c.currentSize += itemBytes
}

func (c *DocumentCache) evictElement(elem *list.Element) {
	c.evictList.Remove(elem)
	entry := elem.Value.(*cacheEntry)
	delete(c.items, entry.key)
	c.currentSize -= entry.byteSize
}

// Len returns the current count of items in the cache.
func (c *DocumentCache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.items)
}

// Stats returns a snapshot of cache performance.
func (c *DocumentCache) Stats() CacheStats {
	c.mu.RLock()
	defer c.mu.RUnlock()

	s := c.stats
	s.ItemCount = len(c.items)
	s.MemoryBytes = c.currentSize
	return s
}

// Clear flushes all cached entries.
func (c *DocumentCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.items = make(map[string]*list.Element)
	c.evictList.Init()
	c.currentSize = 0
}
