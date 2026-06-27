package lumina

import (
	"encoding/json"
	"encoding/xml"
	"html/template"
	"io"
	"net/http"
	"strings"
)

// Context wraps http.ResponseWriter and *http.Request, providing convenient
// helpers for sending JSON, XML, HTML responses and accessing request data.
type Context struct {
	Response http.ResponseWriter
	Request  *http.Request
	params   map[string]string
	status   int
}

// Param returns the value of a named URL path parameter.
// Returns an empty string if the parameter is not found.
func (c *Context) Param(name string) string {
	return c.params[name]
}

// Query returns the value of a query string parameter.
// Returns an empty string if the parameter is not present.
func (c *Context) Query(name string) string {
	return c.Request.URL.Query().Get(name)
}

// QueryDefault returns the query parameter value or a default if missing.
func (c *Context) QueryDefault(name, defaultVal string) string {
	if v := c.Request.URL.Query().Get(name); v != "" {
		return v
	}
	return defaultVal
}

// Header returns the value of a request header.
func (c *Context) Header(key string) string {
	return c.Request.Header.Get(key)
}

// SetHeader sets a response header.
func (c *Context) SetHeader(key, value string) {
	c.Response.Header().Set(key, value)
}

// Status sets the HTTP response status code. Returns the context for chaining.
func (c *Context) Status(code int) *Context {
	c.status = code
	return c
}

// ContentType sets the Content-Type response header.
func (c *Context) ContentType(ct string) {
	c.Response.Header().Set("Content-Type", ct)
}

// ---- Response helpers ----

// JSON sends a JSON response with the given status code and data.
func (c *Context) JSON(code int, data interface{}) error {
	c.Response.Header().Set("Content-Type", "application/json; charset=utf-8")
	codeUsed := c.status
	if codeUsed == 0 {
		codeUsed = code
	}
	c.Response.WriteHeader(codeUsed)
	return json.NewEncoder(c.Response).Encode(data)
}

// JSONPretty sends an indented JSON response.
func (c *Context) JSONPretty(code int, data interface{}) error {
	c.Response.Header().Set("Content-Type", "application/json; charset=utf-8")
	codeUsed := c.status
	if codeUsed == 0 {
		codeUsed = code
	}
	c.Response.WriteHeader(codeUsed)
	enc := json.NewEncoder(c.Response)
	enc.SetIndent("", "  ")
	return enc.Encode(data)
}

// XML sends an XML response with the given status code and data.
func (c *Context) XML(code int, data interface{}) error {
	c.Response.Header().Set("Content-Type", "application/xml; charset=utf-8")
	codeUsed := c.status
	if codeUsed == 0 {
		codeUsed = code
	}
	c.Response.WriteHeader(codeUsed)
	return xml.NewEncoder(c.Response).Encode(data)
}

// HTML sends an HTML string response.
func (c *Context) HTML(code int, html string) error {
	c.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	codeUsed := c.status
	if codeUsed == 0 {
		codeUsed = code
	}
	c.Response.WriteHeader(codeUsed)
	_, err := io.WriteString(c.Response, html)
	return err
}

// HTMLTemplate executes a Go template and sends the result as HTML.
func (c *Context) HTMLTemplate(code int, tmpl *template.Template, data interface{}) error {
	c.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
	codeUsed := c.status
	if codeUsed == 0 {
		codeUsed = code
	}
	c.Response.WriteHeader(codeUsed)
	return tmpl.Execute(c.Response, data)
}

// String sends a plain-text response.
func (c *Context) String(code int, text string) error {
	c.Response.Header().Set("Content-Type", "text/plain; charset=utf-8")
	codeUsed := c.status
	if codeUsed == 0 {
		codeUsed = code
	}
	c.Response.WriteHeader(codeUsed)
	_, err := io.WriteString(c.Response, text)
	return err
}

// NoContent sends a 204 No Content response.
func (c *Context) NoContent() {
	c.Response.WriteHeader(http.StatusNoContent)
}

// Redirect sends an HTTP redirect.
func (c *Context) Redirect(code int, url string) {
	http.Redirect(c.Response, c.Request, url, code)
}

// ---- Request body helpers ----

// BindJSON decodes the request body as JSON into the provided value.
func (c *Context) BindJSON(v interface{}) error {
	defer c.Request.Body.Close()
	return json.NewDecoder(c.Request.Body).Decode(v)
}

// BindXML decodes the request body as XML into the provided value.
func (c *Context) BindXML(v interface{}) error {
	defer c.Request.Body.Close()
	return xml.NewDecoder(c.Request.Body).Decode(v)
}

// BindForm parses form data and stores the result in a map.
func (c *Context) BindForm() (map[string]string, error) {
	if err := c.Request.ParseForm(); err != nil {
		return nil, err
	}
	result := make(map[string]string, len(c.Request.Form))
	for k, vals := range c.Request.Form {
		result[k] = strings.Join(vals, ",")
	}
	return result, nil
}

// ---- Error helpers ----

// Error sends an error response as JSON.
func (c *Context) Error(code int, message string) {
	c.JSON(code, map[string]string{"error": message})
}

// InternalError sends a 500 Internal Server Error as JSON.
func (c *Context) InternalError(err error) {
	c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
}

// BadRequest sends a 400 Bad Request as JSON.
func (c *Context) BadRequest(message string) {
	c.JSON(http.StatusBadRequest, map[string]string{"error": message})
}

// NotFound sends a 404 Not Found as JSON.
func (c *Context) NotFound(message string) {
	if message == "" {
		message = "resource not found"
	}
	c.JSON(http.StatusNotFound, map[string]string{"error": message})
}
