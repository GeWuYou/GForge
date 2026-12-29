@tool
extends EditorPlugin

## Loopback-only HTTP hot-reload bridge for GForge exported game assets.
## Listens exclusively on 127.0.0.1, buffers full HTTP/1.1 requests + Content-Length,
## flushes responses cleanly before disconnect, and applies targeted fs.update_file()
## refreshes guarded by fs.is_scanning().

const LOOPBACK_HOST := "127.0.0.1"
const DEFAULT_PORT := 18742
const PORT_SETTING := "gforge/bridge/port"
const MAX_REQUEST_BYTES := 65536
const MAX_PEERS := 16
const IDLE_TIMEOUT_MSEC := 5000

var _server: TCPServer = null
var _peers: Array[Dictionary] = []
var _port: int = DEFAULT_PORT
var _pending_files: Array[String] = []
var _pending_full_scan: bool = false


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
	for conn in _peers:
		var peer: StreamPeerTCP = conn["peer"]
		if peer != null:
			peer.disconnect_from_host()
	_peers.clear()
	_pending_files.clear()
	_pending_full_scan = false
	if _server != null:
		_server.stop()
		_server = null


func _process(_delta: float) -> void:
	_drain_pending_filesystem_refresh()
	if _server == null or not _server.is_listening():
		return

	var now := Time.get_ticks_msec()
	while _server.is_connection_available():
		var peer := _server.take_connection()
		if peer == null:
			break
		if _peers.size() >= MAX_PEERS:
			peer.disconnect_from_host()
			continue
		_peers.append({
			"peer": peer,
			"in_buf": PackedByteArray(),
			"out_buf": PackedByteArray(),
			"out_offset": 0,
			"writing": false,
			"last_active": now,
		})

	var remaining: Array[Dictionary] = []
	for conn in _peers:
		var peer: StreamPeerTCP = conn["peer"]
		peer.poll()
		var status := peer.get_status()
		if status == StreamPeerTCP.STATUS_CONNECTING:
			if now - int(conn["last_active"]) <= IDLE_TIMEOUT_MSEC:
				remaining.append(conn)
			else:
				peer.disconnect_from_host()
			continue
		if status != StreamPeerTCP.STATUS_CONNECTED:
			continue

		if bool(conn["writing"]):
			if _flush_response(conn, now):
				remaining.append(conn)
			else:
				peer.disconnect_from_host()
			continue

		var avail := peer.get_available_bytes()
		if avail > 0:
			var in_buf: PackedByteArray = conn["in_buf"]
			var room := MAX_REQUEST_BYTES - in_buf.size()
			if room <= 0:
				_queue_json_response(conn, 413, "{\"error\":\"payload too large\"}")
				if _flush_response(conn, now):
					remaining.append(conn)
				else:
					peer.disconnect_from_host()
				continue
			var read_res := peer.get_partial_data(mini(avail, room))
			if int(read_res[0]) == OK:
				var chunk: PackedByteArray = read_res[1]
				if chunk.size() > 0:
					in_buf.append_array(chunk)
					conn["in_buf"] = in_buf
					conn["last_active"] = now

		var complete_res := _try_parse_complete_http(conn["in_buf"])
		if bool(complete_res["ready"]):
			_handle_parsed_request(conn, complete_res)
			if _flush_response(conn, now):
				remaining.append(conn)
			else:
				peer.disconnect_from_host()
			continue

		if now - int(conn["last_active"]) > IDLE_TIMEOUT_MSEC:
			peer.disconnect_from_host()
			continue
		remaining.append(conn)

	_peers = remaining


func _try_parse_complete_http(buf: PackedByteArray) -> Dictionary:
	if buf.is_empty():
		return {"ready": false}
	var raw := buf.get_string_from_utf8()
	var sep := raw.find("\r\n\r\n")
	var sep_len := 4
	if sep < 0:
		sep = raw.find("\n\n")
		sep_len = 2
	if sep < 0:
		return {"ready": false}

	var header_block := raw.substr(0, sep)
	var body_start := header_block.to_utf8_buffer().size() + sep_len
	var content_length := 0
	for line in header_block.split("\n"):
		var lower := line.strip_edges().to_lower()
		if lower.begins_with("content-length:"):
			var val := lower.substr("content-length:".length()).strip_edges()
			if val.is_valid_int():
				content_length = maxi(0, val.to_int())
			break

	if body_start + content_length > MAX_REQUEST_BYTES:
		return {"ready": true, "too_large": true}
	if buf.size() < body_start + content_length:
		return {"ready": false}

	var body_bytes := buf.slice(body_start, body_start + content_length)
	return {
		"ready": true,
		"too_large": false,
		"header": header_block,
		"body": body_bytes.get_string_from_utf8(),
	}


func _handle_parsed_request(conn: Dictionary, req: Dictionary) -> void:
	if bool(req.get("too_large", false)):
		_queue_json_response(conn, 413, "{\"error\":\"payload too large\"}")
		return

	var header_block: String = str(req["header"])
	var first_line := header_block.get_slice("\n", 0).strip_edges()
	var parts := first_line.split(" ", false)
	if parts.size() < 2:
		_queue_json_response(conn, 400, "{\"error\":\"bad request\"}")
		return

	var method := parts[0].to_upper()
	var target_path := parts[1].get_slice("?", 0)
	if method == "GET" and target_path == "/health":
		_queue_json_response(conn, 200, "{\"status\":\"ok\",\"engine\":\"godot4\"}")
		return
	if method != "POST" or (target_path != "/reload" and target_path != "/reload/"):
		_queue_json_response(conn, 404, "{\"error\":\"not found\"}")
		return

	_schedule_refresh_from_body(str(req.get("body", "")))
	_drain_pending_filesystem_refresh()
	_queue_json_response(conn, 200, "{\"status\":\"reloading\",\"engine\":\"godot4\"}")


func _schedule_refresh_from_body(body_str: String) -> void:
	var matched_any := false
	if not body_str.strip_edges().is_empty():
		var parsed: Variant = JSON.parse_string(body_str)
		if typeof(parsed) == TYPE_DICTIONARY and parsed.has("artifacts") and typeof(parsed["artifacts"]) == TYPE_ARRAY:
			for raw_item in parsed["artifacts"]:
				var res_path := _to_res_path(str(raw_item))
				if not res_path.is_empty():
					if not _pending_files.has(res_path):
						_pending_files.append(res_path)
					matched_any = true
	if not matched_any:
		_pending_full_scan = true


func _drain_pending_filesystem_refresh() -> void:
	if not _pending_full_scan and _pending_files.is_empty():
		return
	var fs := EditorInterface.get_resource_filesystem()
	if fs == null or fs.is_scanning():
		return

	if _pending_full_scan:
		_pending_full_scan = false
		_pending_files.clear()
		fs.scan()
		return

	var to_update := _pending_files.duplicate()
	_pending_files.clear()
	var updated_any := false
	for res_path in to_update:
		if FileAccess.file_exists(res_path):
			fs.update_file(res_path)
			updated_any = true
		else:
			_pending_full_scan = true
	if _pending_full_scan and not updated_any and not fs.is_scanning():
		_pending_full_scan = false
		fs.scan()


func _to_res_path(raw_path: String) -> String:
	var norm := raw_path.replace("\\", "/").strip_edges()
	if norm.is_empty():
		return ""
	if norm.begins_with("res://"):
		return norm
	var project_root := ProjectSettings.globalize_path("res://").replace("\\", "/").rstrip("/")
	if norm.begins_with(project_root + "/"):
		return "res://" + norm.substr(project_root.length() + 1)
	if not norm.begins_with("/"):
		var cand := "res://" + norm.trim_prefix("./")
		if FileAccess.file_exists(cand):
			return cand
	return ""


func _queue_json_response(conn: Dictionary, code: int, body: String) -> void:
	var reason := "OK"
	if code == 404:
		reason = "Not Found"
	elif code == 413:
		reason = "Payload Too Large"
	elif code == 400:
		reason = "Bad Request"
	var payload := body.to_utf8_buffer()
	var header := (
		"HTTP/1.1 %d %s\r\n"
		+ "Content-Type: application/json\r\n"
		+ "Content-Length: %d\r\n"
		+ "Connection: close\r\n\r\n"
	) % [code, reason, payload.size()]
	var full := header.to_utf8_buffer()
	full.append_array(payload)
	conn["out_buf"] = full
	conn["out_offset"] = 0
	conn["writing"] = true


func _flush_response(conn: Dictionary, now: int) -> bool:
	var peer: StreamPeerTCP = conn["peer"]
	var out_buf: PackedByteArray = conn["out_buf"]
	var offset: int = int(conn["out_offset"])
	if offset >= out_buf.size():
		return false
	var slice := out_buf.slice(offset, out_buf.size())
	var res := peer.put_partial_data(slice)
	if int(res[0]) != OK:
		return false
	var sent: int = int(res[1])
	if sent > 0:
		offset += sent
		conn["out_offset"] = offset
		conn["last_active"] = now
	if offset >= out_buf.size():
		return false
	return (now - int(conn["last_active"])) <= IDLE_TIMEOUT_MSEC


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
