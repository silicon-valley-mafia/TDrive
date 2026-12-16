package thumbnail

import "time"

// SetMaxBytes changes the cache's byte budget. A smaller budget evicts
// least-recently-used thumbnails right away; files that cannot be removed stay
// accounted for and are retried by later writes, exactly like normal eviction.
func (c *Cache) SetMaxBytes(maxBytes int64) {
	if c == nil || maxBytes <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.maxBytes = maxBytes
	if c.dir == "" || c.checkDir() != nil {
		return
	}
	c.ensureInitLocked()
	if c.inited && !c.indexDirty {
		c.evictLocked()
	}
}

// RemoveUnusedSince removes thumbnails last used before cutoff and reports
// how many entries and bytes were freed. Thumbnails are regenerated on demand,
// so this only trades disk space for a later regeneration.
func (c *Cache) RemoveUnusedSince(cutoff time.Time) (removed int, freed int64) {
	if c == nil || c.dir == "" || c.checkDir() != nil {
		return 0, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ensureInitLocked()
	if !c.inited || c.indexDirty {
		return 0, 0
	}
	for elem := c.lru.Back(); elem != nil; {
		previous := elem.Prev()
		indexed := elem.Value.(entry)
		if indexed.used.Before(cutoff) {
			if c.removeLocked(indexed.name) {
				removed++
				freed += indexed.size
			}
		}
		elem = previous
	}
	return removed, freed
}
