# WS_Server

[English](README.md) · [Русский](README.ru.md) · [Security](SECURITY.md) · [Artur Saleev](https://webeasy.kz)

A free, open-source Go server for live text events. Send job progress to a user, notify a team or refresh a dashboard from any backend that can POST JSON. One binary, one configuration file, no database or broker.

> **Trusted networks only.** Never expose the server directly to the internet. Use a protected reverse proxy or API gateway. There is no authentication or authorization. Anyone with access can claim a UUID, replace a session or join a room. HTTPS encrypts traffic but does not authorize users.

## Quick start

Download your OS and CPU archive and SHA256SUMS from [Releases](https://github.com/ArturSaleev/WS_Server/releases). Compare the checksum before extracting. Linux example for v1.0.0 on AMD64 (use darwin for macOS and arm64 for ARM).

```sh
shasum -a 256 WS_Server_v1.0.0_linux_amd64.tar.gz
tar -xzf WS_Server_v1.0.0_linux_amd64.tar.gz
./WS_Server
```

On Windows use Get-FileHash -Algorithm SHA256, extract the ZIP and run .\WS_Server.exe. Always start in the directory containing config.json. The port listens on all interfaces, so restrict network access first.

### Build from source with a current stable Go toolchain

```sh
git clone https://github.com/ArturSaleev/WS_Server.git
cd WS_Server
go test ./...
go build -o WS_Server .
./WS_Server
```

## WebSocket API · JavaScript

Open a browser console on a local HTTP page. Wait for “connected”, then run the cURL example in another terminal.

```js
const id = "b6d3f7c4-6e89-4b0c-9e5a-27a8c2e5b7c3";
const room = "217d8828-4af4-4d19-b16c-13038c183f65";
const ws = new WebSocket("ws://127.0.0.1:8080/ws?user_id=" + id + "&room_id=" + room);
ws.onopen = () => console.log("connected");
ws.onmessage = e => console.log(JSON.parse(e.data));
```

GET /ws upgrades with required user_id and optional room_id. Use UUIDs with identical spelling everywhere. Invalid IDs return 400, rejected origins 403. The last registered connection wins. One room per connection.

## REST API · cURL

```sh
curl http://127.0.0.1:8080/ping
curl http://127.0.0.1:8080/send -H 'Content-Type: application/json' \
  -d '{"type":"job.done","message":"Ready","user_ids":["b6d3f7c4-6e89-4b0c-9e5a-27a8c2e5b7c3"]}'
```

GET /ping returns 200 ok. POST /send accepts one JSON object. **200 sent does not guarantee delivery**, even when everyone is offline. Errors include 400 for invalid JSON or targets, 405 for other methods and 413 above 10 KiB including whitespace.

### Message format

Both transports use the same object. type is an arbitrary event string and message is text. Both default to empty strings. Unknown fields are dropped. Supply a nonempty user_ids array of UUID strings or a room UUID. **room wins** when both are present, though all supplied targets must be valid. Recipients receive the whole object, including the recipient list.

```json
{"type":"notice","message":"Hello team","user_ids":["b6d3f7c4-6e89-4b0c-9e5a-27a8c2e5b7c3","b5931431-2598-403c-9fad-bf61b414bc1f"]}
```

### WebSocket publishing and presence

Set ws_allow_client_messages to true, restart and reconnect the JavaScript client above. Run after open. Only permitted senders can query online_list. This WebSocket command ignores targets and returns all connected IDs to the requester in unspecified order. Over HTTP the same type is an ordinary event.

```js
ws.send(JSON.stringify({type: "notice", message: "Hello room", room}));
ws.send(JSON.stringify({type: "online_list"}));
```

```json
{"type":"online_list","users":["b6d3f7c4-6e89-4b0c-9e5a-27a8c2e5b7c3"]}
```

Invalid or disallowed WS messages are silently ignored. Inputs above 10 KiB close the connection (1009). The server sends Ping every 54 seconds and expects Pong within 60 seconds of connection or the previous Pong. Keep reading frames.

## config.json

Restart after editing. See the [sample](config.json).

| Key | Meaning |
|---|---|
| server_mode | http for HTTP/WS or https for HTTPS/WSS |
| port | TCP port as a string, sample "8080" |
| cert_file_path | HTTPS certificate chain in PEM format |
| key_file_path | HTTPS private key in PEM format |
| allowed_origins | Exact WS Origin values such as ["https://app.example.org"]. Missing or empty list allows all. Missing Origin always passes. |
| ws_allow_client_messages | false disables WS publishing and presence queries. HTTP remains enabled. |
| ws_allowed_senders | UUID list when enabled. Empty allows everyone. |

For TLS choose https, set both paths to readable files and use https:// and wss:// with the certificate hostname. For proxy termination use HTTP on a private interface behind a firewall.

## Backend examples

### PHP 8 · ext-curl

```php
<?php
$c = curl_init('http://127.0.0.1:8080/send');
curl_setopt_array($c, [
    CURLOPT_HTTPHEADER => ['Content-Type: application/json'],
    CURLOPT_POSTFIELDS => json_encode(['type'=>'notice', 'message'=>'Hello',
        'user_ids'=>['b6d3f7c4-6e89-4b0c-9e5a-27a8c2e5b7c3']], JSON_THROW_ON_ERROR),
    CURLOPT_TIMEOUT => 5, CURLOPT_FAILONERROR => true,
]);
if (curl_exec($c) === false) throw new RuntimeException(curl_error($c));
```

### Laravel

```php
use Illuminate\Support\Facades\Http;

Http::timeout(5)->post('http://127.0.0.1:8080/send', [
    'type' => 'notice', 'message' => 'Hello',
    'room' => '217d8828-4af4-4d19-b16c-13038c183f65',
])->throw();
```

### Python 3

```python
import json
from urllib.request import Request, urlopen

event = {"type": "notice", "message": "Hello",
         "user_ids": ["b6d3f7c4-6e89-4b0c-9e5a-27a8c2e5b7c3"]}
req = Request("http://127.0.0.1:8080/send", json.dumps(event).encode(),
              {"Content-Type": "application/json"})
with urlopen(req, timeout=5) as response:
    print(response.read().decode())
```

### Go

```go
package main

import (
    "log"
    "net/http"
    "strings"
    "time"
)

func main() {
    client := http.Client{Timeout: 5 * time.Second}
    body := strings.NewReader(`{"type":"notice","message":"Hello","room":"217d8828-4af4-4d19-b16c-13038c183f65"}`)
    resp, err := client.Post("http://127.0.0.1:8080/send", "application/json", body)
    if err != nil { log.Fatal(err) }
    defer resp.Body.Close()
    log.Print(resp.Status)
}
```

## Architecture and limits

One process routes events through in-memory user and room maps. Each connection has a reader and writer. A full 256-message queue disconnects that client. Offline messages are lost. No history, retries, cross-instance routing or external services.

[MIT License](LICENSE) © 2025 Artur Saleev · [Third-party notices](THIRD_PARTY_NOTICES)
