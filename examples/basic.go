//go:build ignore

package main

import (
	"fmt"
	"net/http"

	"github.com/ViuthKLS/Lumina"
)

func main() {
	r := lumina.New()

	// Global middleware.
	r.Use(lumina.Logger(), lumina.Recovery())
	r.Use(lumina.CORS(nil))

	// Simple route.
	r.Get("/", func(c *lumina.Context) {
		c.JSON(http.StatusOK, map[string]string{
			"message": "Welcome to Lumina!",
		})
	})

	// Route with path parameter.
	r.Get("/hello/:name", func(c *lumina.Context) {
		name := c.Param("name")
		c.JSON(http.StatusOK, map[string]string{
			"message": fmt.Sprintf("Hello, %s!", name),
		})
	})

	// Query parameters.
	r.Get("/search", func(c *lumina.Context) {
		q := c.Query("q")
		page := c.QueryDefault("page", "1")
		c.JSON(http.StatusOK, map[string]string{
			"query": q,
			"page":  page,
		})
	})

	// POST with JSON body.
	r.Post("/echo", func(c *lumina.Context) {
		var body map[string]interface{}
		if err := c.BindJSON(&body); err != nil {
			c.BadRequest("invalid JSON")
			return
		}
		c.JSON(http.StatusOK, body)
	})

	// Grouped routes with per-group rate limiter.
	r.Group("/api/v1", func(sub *lumina.Router) {
		sub.Get("/status", func(c *lumina.Context) {
			c.JSON(http.StatusOK, map[string]string{
				"status": "ok",
			})
		})

		sub.Get("/items/:id", func(c *lumina.Context) {
			c.JSON(http.StatusOK, map[string]string{
				"item_id": c.Param("id"),
			})
		})
	}, lumina.RateLimiter(60, 60)) // 60 req/min scoped to /api/v1

	fmt.Println("Lumina server listening on :8080")
	if err := http.ListenAndServe(":8080", r); err != nil {
		panic(err)
	}
}
