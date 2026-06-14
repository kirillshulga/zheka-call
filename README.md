# Video Call

Minimal WebRTC signaling server with a browser demo client.

## Run locally

```bash
ADDR=127.0.0.1:18080 go run ./cmd/server
```

Open the app in two browser tabs:

- `http://localhost:18080/`
- or `http://127.0.0.1:18080/`

## How to test the demo

1. Pick the same room name in both tabs.
2. Leave the default `Demo stream` selected for the fastest no-permission walkthrough.
3. Click `Connect` in both tabs.
4. The two peers will exchange `offer`, `answer`, and `ice_candidate` through the Go server.

## Camera mode

- Switch `Source` to `Camera + mic` if you want a real media stream.
- On `localhost`, browsers usually allow `getUserMedia` without HTTPS.
- If camera permission is denied, the UI falls back to the demo stream so the call still works.

## Notes

- The `Room` model is limited to two participants.
- The demo client uses a deterministic initiator rule based on client IDs so only one tab creates the offer.
- `ADDR` can be changed if port `18080` is busy.
