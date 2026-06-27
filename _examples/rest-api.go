//go:build ignore

package main

import (
	"net/http"
	"sync"
	"time"

	"github.com/ViuthKLS/Lumina"
)

// User represents a user resource in the API.
type User struct {
	ID        int       `json:"id"`
	Name      string    `json:"name" validate:"required,min=2,max=50"`
	Email     string    `json:"email" validate:"required,email"`
	CreatedAt time.Time `json:"created_at"`
}

var (
	users   = []User{}
	usersMu sync.Mutex
	nextID  = 1
)

func main() {
	r := lumina.New()

	// Global middleware.
	r.Use(lumina.Logger(), lumina.Recovery())
	r.Use(lumina.CORS(nil))
	r.Use(lumina.RateLimiter(100, time.Minute))

	// Health check.
	r.Get("/health", func(c *lumina.Context) {
		c.JSON(http.StatusOK, map[string]string{"status": "healthy"})
	})

	// REST API routes.
	r.Group("/api", func(api *lumina.Router) {

		// List all users.
		api.Get("/users", func(c *lumina.Context) {
			usersMu.Lock()
			defer usersMu.Unlock()

			// Make a copy to avoid data races.
			result := make([]User, len(users))
			copy(result, users)
			c.JSON(http.StatusOK, result)
		})

		// Get user by ID.
		api.Get("/users/:id", func(c *lumina.Context) {
			// In a real app you'd look up by ID.
			c.JSON(http.StatusOK, map[string]string{
				"note": "user lookup not implemented in this example",
				"id":   c.Param("id"),
			})
		})

		// Create a new user.
		api.Post("/users", func(c *lumina.Context) {
			var user User
			if err := c.BindJSON(&user); err != nil {
				c.JSON(http.StatusBadRequest, map[string]string{
					"error": "invalid JSON body",
				})
				return
			}

			// Validate using Lumina's struct tag validator.
			if err := lumina.Validate(user); err != nil {
				c.JSON(http.StatusUnprocessableEntity, map[string]interface{}{
					"error":   "validation failed",
					"details": err.Error(),
				})
				return
			}

			usersMu.Lock()
			user.ID = nextID
			nextID++
			user.CreatedAt = time.Now()
			users = append(users, user)
			usersMu.Unlock()

			c.JSON(http.StatusCreated, user)
		})
	})

	http.ListenAndServe(":8080", r)
}
