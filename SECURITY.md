# Security model

Run WS_Server only on a trusted network or behind a protected reverse proxy or API gateway. Never expose its listening port directly to the public internet. Bind access with firewall rules or network isolation. The server listens on all interfaces.

- Authenticate clients at the gateway before upgrading /ws. Derive user_id from the verified session, strip client-supplied IDs and validate room membership. UUIDs are identifiers. Anyone who can choose an ID can replace its current connection and receive its events.
- Restrict POST /send to authorized backend services. Browser forms can submit bodies and the endpoint does not require a particular Content-Type. Enforce request and connection rate limits and a maximum connection count upstream.
- Keep WS publishing disabled for untrusted clients. Enabled senders can enumerate all online UUIDs and target any room or user. A handshake proxy alone cannot enforce per-message permissions. All recipients see user_ids.
- Set allowed_origins to exact trusted browser origins. An absent Origin passes and non-browser clients can forge the header. This check applies only to /ws.
- Use TLS with a valid certificate and protect private keys. HTTPS/WSS encrypt traffic without granting authorization. Forward Upgrade and Connection headers and allow idle periods longer than the heartbeat interval.
- Run as an unprivileged user. Avoid logging query strings or message contents. Update Go and dependencies before building releases.
- HTTP 200 means the server accepted the request. There are no delivery receipts, persistence or offline queues.

## Reporting

Use GitHub private vulnerability reporting if available or contact [Artur Saleev](https://webeasy.kz) privately. Include the affected version and a minimal reproduction with synthetic data. Keep secrets and personal data out of reports.
