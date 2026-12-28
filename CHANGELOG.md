# Changelog

## 1.0.0 (unreleased)

First stable release candidate for the standalone Go messaging server.

### Added

- Optional allowed_origins for browser WebSocket connections.
- English and Russian documentation, security guidance, tests and automated release packaging.

### Fixed

- Reconnection now replaces the previous socket and removes stale room membership.
- Slow recipients are disconnected without closing a queue still in use.
- Authorized WebSocket senders can request online_list without a recipient.

### Compatibility

- Existing endpoints and message fields remain available. Room routing takes precedence.
- Invalid handshake UUIDs now return HTTP 400 before upgrade. Malformed WebSocket targets are ignored.
- POST /send rejects trailing JSON and bodies over 10 KiB. HTTP timeouts now apply.
- Unknown nonempty server modes stop startup. An omitted mode still selects HTTP.
