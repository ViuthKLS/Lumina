//go:build ignore

package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/ViuthKLS/Lumina"
)

func main() {
	r := lumina.New()
	r.Use(lumina.Logger())

	// Create a WebSocket hub for broadcasting messages.
	hub := lumina.NewHub()
	go hub.Run()

	// Register WebSocket endpoint — each connected client is
	// automatically registered with the hub.
	r.HandleWebSocket("/ws", hub)

	// Serve a simple chat client.
	r.Get("/", func(c *lumina.Context) {
		c.HTML(http.StatusOK, `<!DOCTYPE html>
<html>
<head><title>Lumina WebSocket Chat</title></head>
<body>
<h2>Lumina WebSocket Chat</h2>
<input id="msg" placeholder="Type a message..." />
<button onclick="send()">Send</button>
<ul id="log"></ul>
<script>
var ws = new WebSocket("ws://" + location.host + "/ws");
ws.onmessage = function(e) {
	var li = document.createElement("li");
	li.textContent = e.data;
	document.getElementById("log").appendChild(li);
};
function send() {
	var input = document.getElementById("msg");
	ws.send(input.value);
	input.value = "";
}
</script>
</body>
</html>`)
	})

	fmt.Println("WebSocket server listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", r))
}
