package utils

import (
	"fmt"
	"testing"
	"time"
)

func TestCacheSetBoundsEntryCount(t *testing.T) {
	const wantCap = 1024

	InitCacheManager()

	const inserted = wantCap + 256
	for i := 0; i < inserted; i++ {
		Cache.Set(fmt.Sprintf("thumb:bucket:key:%d", i), []byte("thumbnail"), time.Hour)
	}

	count := 0
	Cache.cache.Range(func(_, _ interface{}) bool {
		count++
		return true
	})
	if count > wantCap {
		t.Fatalf("expected at most %d cache entries, got %d", wantCap, count)
	}
	if count == 0 {
		t.Fatal("expected the cache to hold recent entries")
	}

	newest := fmt.Sprintf("thumb:bucket:key:%d", inserted-1)
	if got := Cache.Get(newest); got == nil {
		t.Errorf("expected the newest entry %q to remain cached", newest)
	}
}

func TestCacheSetRemovesExpiredEntries(t *testing.T) {
	InitCacheManager()
	Cache.Set("expired", []byte("old"), -time.Second)

	Cache.Set("fresh", []byte("new"), time.Hour)

	if _, ok := Cache.cache.Load("expired"); ok {
		t.Fatal("expected Set to remove an expired entry")
	}
	if got := Cache.Get("fresh"); got == nil {
		t.Fatal("expected the fresh entry to remain cached")
	}
}
