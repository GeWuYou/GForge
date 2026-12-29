@tool
extends EditorPlugin

## Loopback-only HTTP hot-reload bridge for GForge exported game assets.
## Listens exclusively on 127.0.0.1 and triggers EditorFileSystem.scan() on POST /reload.

const LOOPBACK_HOST := "127.0.0.1"
const DEFAULT_PORT := 18742
const PORT_SETTING := "gforge/bridge/port"
const MAX_REQUEST_BYTES := 65536

var _server: TCPServer = null
var _peers: Array[StreamPeerTCP] = []
var _port: int = DEFAULT_PORT


func _enter_tree() -> void:
	_port = _resolve_listen_port()
	_server = TCPServer.new()
	var err := _server.listen(_port, LOOPBACK_HOST)
	if err != OK:
		push_warning("GForge Bridge: failed to bind %s:%d (error %d)" % [LOOPBACK_HOST, _port, err])
		_server = null
		return
	set_process(true)
	print("GForge Bridge: listening on http://%s:%d/reload" % [LOOPBACK_HOST, _port])


func _exit_tree() -> void:
	set_process(false)
	for peer in _peers:
		peer.disconnect_from_host()
	_peers.clear()
	if _server != null:
		_server.stop()
		_server = null


func _process(_delta: float) -> void:
	if _server == null or not _server.is_listening():
		return

	while _server.is_connection_available():
		var peer := _server.take_connection()
		if peer != null:
			_peers.append(peer)

	var remaining: Array[StreamPeerTCP] = []
	for peer in _peers:
		peer.poll()
		var status := peer.get_status()
		if status == StreamPeerTCP.STATUS_CONNECTING:
			remaining.append(peer)
			continue
		if status != StreamPeerTCP.STATUS_CONNECTED:
			continue

		var avail := peer.get_available_bytes()
		if avail <= 0:
			remaining.append(peer)
			continue

		var read_len := mini(avail, MAX_REQUEST_BYTES)
		var raw := peer.get_utf8_string(read_len)
		_handle_http_request(peer, raw)
		peer.disconnect_from_host()

	_peers = remaining


func _handle_http_request(peer: StreamPeerTCP, raw: String) -> void:
	var first_line := raw.get_slice("\n", 0).strip_edges()
	var parts := first_line.split(" ", false)
	if parts.size() < 2:
		_send_json_response(peer, 400, "{\"error\":\"bad request\"}")
		return

	var method := parts[0].to_upper()
	var target_path := parts[1]
	if method == "GET" and target_path == "/health":
		_send_json_response(peer, 200, "{\"status\":\"ok\",\"engine\":\"godot4\"}")
		return
	if method != "POST" or (target_path != "/reload" and target_path != "/reload/"):
		_send_json_response(peer, 404, "{\"error\":\"not found\"}")
		return

	var fs := EditorInterface.get_resource_filesystem()
	if fs != null:
		fs.scan()
	_send_json_response(peer, 200, "{\"status\":\"reloading\",\"engine\":\"godot4\"}")


func _send_json_response(peer: StreamPeerTCP, code: int, body: String) -> void:
	var reason := "OK" if code == 200 else ("Not Found" if code == 404 else "Bad Request")
	var payload := body.to_utf8_buffer()
	var header := (
		"HTTP/1.1 %d %s\r\n"
		+ "Content-Type: application/json\r\n"
		+ "Content-Length: %d\r\n"
		+ "Connection: close\r\n\r\n"
	) % [code, reason, payload.size()]
	peer.put_data(header.to_utf8_buffer())
	peer.put_data(payload)


func _resolve_listen_port() -> int:
	var env_port := OS.get_environment("GFORGE_BRIDGE_PORT")
	if env_port.is_valid_int():
		var parsed := env_port.to_int()
		if parsed >= 1024 and parsed <= 65535:
			return parsed
	if ProjectSettings.has_setting(PORT_SETTING):
		var configured := int(ProjectSettings.get_setting(PORT_SETTING))
		if configured >= 1024 and configured <= 65535:
			return configured
	return DEFAULT_PORT
