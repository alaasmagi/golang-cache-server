package main

import (
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/joho/godotenv"
)

var ApiKey string

func init() {
	err := godotenv.Load()
	if err != nil {
		log.Printf("Opening .env file failed: %v", err)
		return
	}

	ApiKey = os.Getenv("API_KEY")
	if ApiKey == "" {
		log.Fatalf("Missing API_KEY in .env or environment")
		return
	}
}

type item struct {
	Value      []byte
	Expiration int64
}

type Cache struct {
	mu    sync.RWMutex
	items map[string]item
}

func NewCache() *Cache {
	c := &Cache{items: make(map[string]item)}
	go c.cleanup()
	return c
}

func (c *Cache) Set(key string, value []byte, ttl time.Duration) {
	c.mu.Lock()
	c.items[key] = item{
		Value:      value,
		Expiration: time.Now().Add(ttl).UnixNano(),
	}
	c.mu.Unlock()
}

func (c *Cache) Get(key string) ([]byte, bool) {
	c.mu.RLock()
	it, ok := c.items[key]
	c.mu.RUnlock()
	if !ok || time.Now().UnixNano() > it.Expiration {
		return nil, false
	}
	return it.Value, true
}

func (c *Cache) cleanup() {
	for {
		time.Sleep(time.Second)
		now := time.Now().UnixNano()
		c.mu.Lock()
		for k, it := range c.items {
			if now > it.Expiration {
				delete(c.items, k)
			}
		}
		c.mu.Unlock()
	}
}

func auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+ApiKey {
			http.Error(w, "Unauthorized", 401)
			return
		}
		next(w, r)
	}
}

var cache = NewCache()

func setHandler(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	ttlStr := r.URL.Query().Get("ttl")

	body, _ := io.ReadAll(r.Body)

	ttl, err := time.ParseDuration(ttlStr + "ms")
	if err != nil {
		http.Error(w, "invalid ttl", 400)
		return
	}

	cache.Set(key, body, ttl)

	_, err = w.Write([]byte("OK"))
	if err != nil {
		log.Printf("Error writing response: %v", err)
		return
	}
}

func getHandler(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	val, ok := cache.Get(key)
	if !ok {
		http.Error(w, "not found", 404)
		return
	}

	_, err := w.Write(val)
	if err != nil {
		log.Printf("Error writing response: %v", err)
		return
	}
}

func main() {
	http.HandleFunc("/set", auth(setHandler))
	http.HandleFunc("/get", auth(getHandler))

	log.Println("Cache server running on :8080")

	err := http.ListenAndServe(":8080", nil)
	if err != nil {
		log.Fatalf("Serving HTTP failed: , %v", err)
		return
	}
}
