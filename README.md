# Lumina — Lightweight HTTP Router & Framework for Go

[![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8?logo=go)](https://go.dev)
[![License](https://img.shields.io/badge/license-MIT-green)](LICENSE)

**Lumina** is a lightweight, zero-dependency (except WebSocket) HTTP router and micro-framework for Go. It uses a **radix tree** (compressed trie) for path matching, supports middleware chaining, WebSocket with a hub pattern, struct-tag validation, and automatic OpenAPI 3.0 spec generation.

```
go get github.com/ViuthKLS/Lumina
```

---

## Why I Built This

I've been writing Go HTTP services for a few years — mostly with the standard library, sometimes with `chi`, sometimes with `gin`. Both are great, but I kept wanting something that sat in the middle: the simplicity and stdlib-compatibility of `chi`, with a few more batteries included (validation, WebSocket hub, OpenAPI generation) but without the framework weight of `gin`.

So Lumina was born as a learning project and also as a genuine tool I wanted to use. The radix tree router is something I'd read about in `httprouter` and `echo` — implementing it from scratch was both humbling and incredibly rewarding. It's not the fastest radix tree out there (I'm sure `httprouter`'s is way more optimized), but it works, it's mine, and I understand every line of it.

## What I Learned

Building this was a deeper dive into Go than I'd done before:

- **Radix trees are subtle.** Splitting nodes when a new route shares a partial prefix with an existing one is easy to get wrong. I think I have it right now, but I wrote a lot of edge case tests.
- **Middleware chaining is deceptively simple.** Getting the `func(http.Handler) http.Handler` pattern right and making middleware composition feel natural took several iterations.
- **WebSocket hubs are a known pattern but the details matter.** Register/unregister races, clean shutdown, memory leaks from dead connections — all the things you don't think about until your server runs for a week.
- **Go's reflect package is powerful but verbose.** The validator is probably the ugliest code in this repo, but it works, and struct tags are a genuinely nice UX for validation rules.
- **OpenAPI specs are tedious to write by hand.** Generating them from route definitions is 100% the way to go. My generator is basic right now (no request body schemas, no response schemas), but it gives you a spec you can actually import into tools like Swagger UI or Stoplight.

## Known Issues

- **Radix tree: no backtracking on partial static matches.** If two static children share a prefix and a request matches the wrong branch partially, the lookup doesn't backtrack. In practice this rarely matters because most routes don't share ambiguous prefixes, but it's a known limitation.
- **Wildcard routes (`*`) only work as the final segment.** Same as most routers, but worth noting.
- **Rate limiter is per-instance, not shared.** If you run multiple replicas, the rate limiter doesn't know about the others. Use Redis or similar for production rate limiting.
- **OpenAPI generator only produces path metadata.** It doesn't infer request/response schemas from your Go types (yet). That's the next big feature.
- **No built-in `http.Hijacker` support in the gzip middleware.** Some reverse proxies need it, and our gzip wrapper doesn't support it. If that's a problem, skip the gzip middleware and handle compression at your reverse proxy layer.

---

## Quick Start

```go
package main

import (
    "net/http"
    "github.com/ViuthKLS/Lumina"
)

func main() {
    r := lumina.New()

    r.Get("/hello/:name", func(c *lumina.Context) {
        c.JSON(http.StatusOK, map[string]string{
            "message": "Hello, " + c.Param("name") + "!",
        })
    })

    http.ListenAndServe(":8080", r)
}
```

Run it:

```bash
go run main.go
curl http://localhost:8080/hello/World
# {"message":"Hello, World!"}
```

---

## Features

### Router

- Radix tree (compressed trie) path matching — O(segment) lookup
- Path parameters (`/users/:id`)
- Wildcard matching (`/static/*`)
- Route groups with shared prefix and middleware

```go
r.Get("/users/:id", handler)
r.Post("/users", handler)

r.Group("/api/v1", func(sub *lumina.Router) {
    sub.Get("/status", statusHandler)
}, lumina.RateLimiter(60, time.Minute))
```

### Middleware

Built-in middleware:

| Middleware     | Description                                      |
| -------------- | ------------------------------------------------ |
| `Logger`       | Logs method, path, remote addr, duration         |
| `Recovery`     | Catches panics, logs, returns 500                |
| `CORS`         | Configurable CORS headers with preflight support |
| `RateLimiter`  | Per-IP sliding window rate limiter               |
| `Gzip`         | Compresses responses (accept-encoding: gzip)     |
| `RequestID`    | Injects `X-Request-Id` header                    |

Custom middleware:

```go
r.Use(func(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // before
        next.ServeHTTP(w, r)
        // after
    })
})
```

### Context

The `*Context` type wraps `http.ResponseWriter` and `*http.Request` with helpers:

- `c.JSON(code, data)` / `c.JSONPretty(code, data)`
- `c.XML(code, data)`
- `c.HTML(code, str)` / `c.HTMLTemplate(code, tmpl, data)`
- `c.String(code, text)`
- `c.BindJSON(v)` / `c.BindXML(v)`
- `c.Param(name)`, `c.Query(name)`, `c.Header(key)`
- `c.Error(code, msg)`, `c.BadRequest(msg)`, `c.NotFound(msg)`

### WebSocket Hub

Lumina includes a hub pattern for WebSocket broadcasting:

```go
hub := lumina.NewHub()
go hub.Run()

r.HandleWebSocket("/ws", hub)

// Broadcast to all clients from anywhere:
hub.Broadcast([]byte("hello everyone"))
```

### Struct Tag Validation

Validate structs using `validate` tags:

```go
type User struct {
    Name  string `json:"name" validate:"required,min=2,max=50"`
    Email string `json:"email" validate:"required,email"`
    Age   int    `json:"age"  validate:"min=0,max=150"`
}

if err := lumina.Validate(user); err != nil {
    fmt.Println(err)
}
```

Supported rules: `required`, `min=N`, `max=N`, `email`, `regex=pattern`.

### OpenAPI Generation

Generate an OpenAPI 3.0 spec from your routes:

```go
import "github.com/ViuthKLS/Lumina/docs"

openapi := docs.NewOpenAPIGenerator(r, "My API", "1.0.0", "API description")
r.Get("/openapi.json", openapi.Handler())
```

---

## Project Structure

```
lumina/
├── router.go        # Radix tree router + middleware chaining
├── context.go       # Request context with JSON/HTML/XML helpers
├── middleware.go    # Logging, recovery, CORS, rate limiter, gzip
├── websocket.go     # WebSocket upgrade + hub pattern
├── validator.go     # Struct tag validation
├── docs/
│   └── openapi.go   # OpenAPI 3.0 spec generator
├── examples/
│   ├── basic.go     # Basic routing example
│   └── websocket.go # WebSocket chat example
├── _examples/
│   └── rest-api.go  # Full REST API example
├── go.mod
├── go.sum
├── README.md
└── .gitignore
```

---

## Comparison

| Feature                | Lumina | chi | gin | stdlib |
| ---------------------- | ------ | --- | --- | ------ |
| Radix tree routing     | ✅     | ❌  | ✅  | ❌     |
| Middleware chain        | ✅     | ✅  | ✅  | ❌     |
| Path parameters        | ✅     | ✅  | ✅  | ❌     |
| WebSocket hub          | ✅     | ❌  | ❌  | ❌     |
| Struct validation      | ✅     | ❌  | ✅  | ❌     |
| OpenAPI generation     | ✅     | ❌  | ❌  | ❌     |
| Zero external deps*    | ✅     | ❌  | ✅  | ✅     |

*WebSocket requires `gorilla/websocket`; everything else is stdlib-only.

---

## Contributing

This is a small project, but PRs and issues are welcome. If you find a bug in the radix tree lookup or want to add a feature, feel free to open an issue first so we can chat about it.

---

## License

MIT
