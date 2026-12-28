# WS_Server v1.0.0

Send real-time text events from any HTTP backend to connected WebSocket clients. Route by UUID, address several users at once or publish to a room. Optional client publishing includes an online user list. HTTP, HTTPS, WS and WSS are supported.

This release fixes session replacement and slow-client cleanup, validates UUIDs before upgrade and adds optional browser Origin filtering.

## Installation

1. Choose Linux or macOS (darwin) tar.gz or Windows ZIP. Each system supports amd64 and arm64.
2. Verify the archive against SHA256SUMS and extract it into a new directory.
3. Restrict network access, review SECURITY.md and edit config.json. Client publishing starts disabled.
4. Run ./WS_Server or .\WS_Server.exe from that directory. With the sample settings, http://127.0.0.1:8080/ping returns ok.

## Known limits

No built-in authentication. Use a trusted network or a protected gateway. UUIDs and TLS alone cannot authorize clients. Only one active session per user and one room per session are supported. Inbound messages are limited to 10 KiB. A full outgoing queue disconnects the slow client. HTTP 200 does not confirm receipt. Offline events are lost and separate processes do not share state.

See CHANGELOG.md for compatibility changes. Distributed under MIT with third-party notices.
