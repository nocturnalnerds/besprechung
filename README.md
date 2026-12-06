# Besprechung

## This Readme are AI Generated

An open-source video conferencing platform in Go. **Status: milestone 1.**

## Run

    go run ./cmd/server

Open http://localhost:8080 in two tabs and join the same room. Use headphones,
or mute one device, to avoid audio feedback.

    go test -race ./...

## How it works now

    browser A <----- audio/video (WebRTC, peer to peer) -----> browser B
        \                                                        /
         `--- SSE (server -> browser), POST (browser -> server) -'
                              Go signaling server

Media does not pass through the Go server yet. Dependencies: standard library only.

| Concurrency pattern                           | Where                     |
| --------------------------------------------- | ------------------------- |
| Actor: one goroutine owns all room state      | `Hub.Run`                 |
| Request/reply over channels                   | `Hub.do`                  |
| Non-blocking send, drop slow consumers        | `Hub.deliver`             |
| `select` over events, heartbeat, cancellation | `Hub.events` in `http.go` |
| Context-driven graceful shutdown              | `cmd/server/main.go`      |

## Limits

- Rooms hold at most 6 people (each browser uploads to every other one).
- Camera access works only on localhost or over HTTPS, so other devices need TLS.
- Only STUN is configured; some networks also need a TURN server such as coturn.
- No user authentication or rate limiting: anyone who knows a room name can join.
  Do not expose it publicly yet.
- Rooms live in memory on a single server.

## Roadmap

1. **Signaling and mesh calls** (done)
2. **SFU with Pion**: the server receives each stream once and forwards it
3. **gRPC control plane**: split into signaling and media services
4. **Distribution**: shared room registry, node selection, health checks, failover
5. **Production**: authentication, TLS, TURN, metrics, load tests

## From this line are human written

How To Run:

> go run cmd/server/main.go

API Docs:

```
GET /rooms/{room}/events
Responses:
data: {"type":"<welcome>, <joined>, <left>, <signal>","userId":"<unique_generated_userId>","token":"<generated_token>"}


POST /rooms/{room}/signal?user=ID
-H Authorization: Bearer <token>
-H Content-Type: application/json
-d {"to":"<receiver_id>", "data":"<text>"}

```

Response Type:
| Response Type | Cause| Change|
| --- | --- | ---
| 401 Unauthorized | Wrong / Missing / Expired Token | Authorization : Bearer <token> |
| 404 Not Found | Unknown Receiver <receiver_id> | Identify the receiver, and change the id |
| 400 Bad Request | Missing to / receiver Id<br>Not Json format | Check Request Body, Either missing to/receiver Id or faulty Json Parsing |
| 409  Conflict                | Room is Full                                            | Change server config to higher room capacity, For now Limited to 6 users for lightweight usage                                                                         |

