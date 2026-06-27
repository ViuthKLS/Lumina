package lumina

import (
	"context"
	"net/http"
	"strings"
)

// Router is the core HTTP router using a radix tree for efficient path matching.
type Router struct {
	root       *node
	prefix     string
	middleware []Middleware
	notFound   http.Handler
	routes     *[]*Route
}

// Route represents a registered route with its method and path pattern.
type Route struct {
	Method  string
	Path    string
	Handler http.Handler
}

// Middleware is a function that wraps an http.Handler, providing a
// middleware chain pattern. Return the wrapped handler from your function.
type Middleware func(next http.Handler) http.Handler

// node represents a radix tree node. Each node stores a prefix string,
// static children, optional parameter child (:param), and optional
// wildcard child (*).
type node struct {
	prefix        string
	children      []*node
	handlers      map[string]http.Handler
	paramChild    *node
	paramName     string
	wildcardChild *node
}

// New creates a new Router instance with an empty radix tree.
func New() *Router {
	routes := make([]*Route, 0)
	return &Router{
		root:     &node{handlers: make(map[string]http.Handler)},
		notFound: http.NotFoundHandler(),
		routes:   &routes,
	}
}

// NotFound sets a custom handler for requests that don't match any route.
func (r *Router) NotFound(h http.Handler) {
	r.notFound = h
}

// Use adds middleware to the router. Middleware is applied in the order
// it is added, with the first added being the outermost wrapper.
func (r *Router) Use(m ...Middleware) {
	r.middleware = append(r.middleware, m...)
}

// Handle registers a handler for the given HTTP method and path pattern.
// The path can include :param segments and a * wildcard at the end.
func (r *Router) Handle(method, path string, handler http.Handler) {
	fullPath := cleanPath(r.prefix + path)
	*r.routes = append(*r.routes, &Route{
		Method:  method,
		Path:    fullPath,
		Handler: handler,
	})

	// Apply middleware chain in reverse — first added wraps outermost.
	chain := r.middleware
	finalHandler := handler
	for i := len(chain) - 1; i >= 0; i-- {
		finalHandler = chain[i](finalHandler)
	}

	r.root.insert(method, fullPath, finalHandler)
}

// HandleFunc is a convenience wrapper around Handle that accepts a plain
// http.HandlerFunc instead of an http.Handler.
func (r *Router) HandleFunc(method, path string, handler func(http.ResponseWriter, *http.Request)) {
	r.Handle(method, path, http.HandlerFunc(handler))
}

// Get registers a handler for GET requests at the given path.
// The handler receives a *Context with helper methods for JSON, HTML, etc.
func (r *Router) Get(path string, handler func(*Context)) {
	r.Handle("GET", path, wrapContext(handler))
}

// Post registers a handler for POST requests.
func (r *Router) Post(path string, handler func(*Context)) {
	r.Handle("POST", path, wrapContext(handler))
}

// Put registers a handler for PUT requests.
func (r *Router) Put(path string, handler func(*Context)) {
	r.Handle("PUT", path, wrapContext(handler))
}

// Delete registers a handler for DELETE requests.
func (r *Router) Delete(path string, handler func(*Context)) {
	r.Handle("DELETE", path, wrapContext(handler))
}

// Patch registers a handler for PATCH requests.
func (r *Router) Patch(path string, handler func(*Context)) {
	r.Handle("PATCH", path, wrapContext(handler))
}

// Options registers a handler for OPTIONS requests.
func (r *Router) Options(path string, handler func(*Context)) {
	r.Handle("OPTIONS", path, wrapContext(handler))
}

// Group creates a sub-router that shares the same radix tree but prepends
// a path prefix and inherits middleware. Routes registered inside the
// callback are automatically prefixed.
func (r *Router) Group(prefix string, fn func(sub *Router), m ...Middleware) {
	sub := &Router{
		root:       r.root,
		prefix:     r.prefix + prefix,
		middleware: append(r.middleware, m...),
		notFound:   r.notFound,
		routes:     r.routes,
	}
	fn(sub)
}

// ServeHTTP implements the http.Handler interface, routing requests to
// the matching handler based on method and path.
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	path := cleanPath(req.URL.Path)
	params := make(map[string]string)

	handler, p := r.root.lookup(req.Method, path, params)
	if handler != nil {
		ctx := context.WithValue(req.Context(), paramsKey{}, p)
		req = req.WithContext(ctx)
		handler.ServeHTTP(w, req)
		return
	}

	// Try matching with trailing slash — some clients send it even when
	// the route was registered without one.
	if len(path) > 1 && path[len(path)-1] == '/' {
		handler, p = r.root.lookup(req.Method, path[:len(path)-1], params)
		if handler != nil {
			ctx := context.WithValue(req.Context(), paramsKey{}, p)
			req = req.WithContext(ctx)
			handler.ServeHTTP(w, req)
			return
		}
	}

	r.notFound.ServeHTTP(w, req)
}

// Routes returns a copy of all registered routes. Useful for introspection
// and OpenAPI spec generation.
func (r *Router) Routes() []*Route {
	return *r.routes
}

// ---------------------------------------------------------------------------
// Radix tree operations
// ---------------------------------------------------------------------------

// insert adds a route to the radix tree rooted at this node.
func (n *node) insert(method, path string, handler http.Handler) {
	path = cleanPath(path)

	if path == "/" {
		if n.handlers == nil {
			n.handlers = make(map[string]http.Handler)
		}
		n.handlers[method] = handler
		return
	}

	// Remove leading slash and extract first segment.
	if path[0] == '/' {
		path = path[1:]
	}

	idx := strings.IndexByte(path, '/')
	var segment, remaining string
	if idx == -1 {
		segment = path
		remaining = "/"
	} else {
		segment = path[:idx]
		remaining = path[idx:]
	}

	// ---- Parameter segment (:param) ----
	if strings.HasPrefix(segment, ":") {
		paramName := segment[1:]
		if n.paramChild == nil {
			n.paramChild = &node{paramName: paramName}
		}
		n.paramChild.insert(method, remaining, handler)
		return
	}

	// ---- Wildcard segment (*) ----
	if segment == "*" {
		if n.wildcardChild == nil {
			n.wildcardChild = &node{}
		}
		if n.wildcardChild.handlers == nil {
			n.wildcardChild.handlers = make(map[string]http.Handler)
		}
		n.wildcardChild.handlers[method] = handler
		return
	}

	// ---- Static segment ----
	// Check for common prefix with existing children.
	for _, child := range n.children {
		common := commonPrefix(segment, child.prefix)
		if common > 0 {
			if common == len(child.prefix) && common == len(segment) {
				// Exact match — continue insertion into this child.
				child.insert(method, remaining, handler)
				return
			}

			// Partial match — need to split the existing child.
			if common < len(child.prefix) {
				split := &node{
					prefix:        child.prefix[common:],
					children:      child.children,
					handlers:      child.handlers,
					paramChild:    child.paramChild,
					wildcardChild: child.wildcardChild,
					paramName:     child.paramName,
				}
				child.prefix = child.prefix[:common]
				child.children = []*node{split}
				child.handlers = nil
				child.paramChild = nil
				child.wildcardChild = nil
			}

			// If the segment has extra characters beyond the common prefix,
			// add a new child node for the remainder.
			if common < len(segment) {
				remainder := segment[common:]
				extra := &node{prefix: remainder}
				extra.insert(method, remaining, handler)
				child.children = append(child.children, extra)
			} else {
				child.insert(method, remaining, handler)
			}
			return
		}
	}

	// No common prefix with any child — add as a brand-new child.
	child := &node{prefix: segment}
	child.insert(method, remaining, handler)
	n.children = append(n.children, child)
}

// lookup walks the radix tree to find a handler for the given method and path.
// Path parameters are extracted and stored in the params map.
func (n *node) lookup(method, path string, params map[string]string) (http.Handler, map[string]string) {
	path = cleanPath(path)

	if path == "/" {
		if h, ok := n.handlers[method]; ok {
			return h, params
		}
		if h, ok := n.handlers["OPTIONS"]; ok {
			return h, params
		}
		return nil, nil
	}

	// Remove leading slash.
	if path[0] == '/' {
		path = path[1:]
	}

	// Split off the first segment.
	idx := strings.IndexByte(path, '/')
	var segment, remaining string
	if idx == -1 {
		segment = path
		remaining = "/"
	} else {
		segment = path[:idx]
		remaining = path[idx:]
	}

	// 1. Try static children.
	for _, child := range n.children {
		if strings.HasPrefix(segment, child.prefix) || strings.HasPrefix(child.prefix, segment) {
			if len(segment) >= len(child.prefix) && segment[:len(child.prefix)] == child.prefix {
				if child.prefix == segment {
					if h, p := child.lookup(method, remaining, params); h != nil {
						return h, p
					}
				} else {
					// segment is longer than child.prefix — pass the remainder.
					tail := segment[len(child.prefix):] + remaining
					if h, p := child.lookup(method, "/"+tail, params); h != nil {
						return h, p
					}
				}
			}
		}
	}

	// 2. Try :param child.
	if n.paramChild != nil && len(segment) > 0 {
		params[n.paramChild.paramName] = segment
		if h, p := n.paramChild.lookup(method, remaining, params); h != nil {
			return h, p
		}
		delete(params, n.paramChild.paramName)
	}

	// 3. Try * wildcard child.
	if n.wildcardChild != nil {
		if h, ok := n.wildcardChild.handlers[method]; ok {
			rest := segment
			if remaining != "/" {
				rest += remaining
			}
			params["*"] = rest
			return h, params
		}
	}

	return nil, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// wrapContext wraps a Context-based handler into an http.Handler.
func wrapContext(handler func(*Context)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		c := &Context{Response: w, Request: req, params: getParams(req.Context())}
		handler(c)
	})
}

// cleanPath normalizes a URL path — ensures a leading slash and strips
// trailing slashes (except for the root path).
func cleanPath(path string) string {
	if path == "" {
		return "/"
	}
	if path[0] != '/' {
		path = "/" + path
	}
	if len(path) > 1 && path[len(path)-1] == '/' {
		path = path[:len(path)-1]
	}
	return path
}

// commonPrefix returns the length of the longest common prefix of a and b.
func commonPrefix(a, b string) int {
	max := len(a)
	if len(b) < max {
		max = len(b)
	}
	i := 0
	for i < max && a[i] == b[i] {
		i++
	}
	return i
}

// paramsKey is an unexported type used as a context key for URL parameters.
type paramsKey struct{}

// getParams extracts URL parameters from the request context.
func getParams(ctx context.Context) map[string]string {
	params, _ := ctx.Value(paramsKey{}).(map[string]string)
	if params == nil {
		return make(map[string]string)
	}
	return params
}
