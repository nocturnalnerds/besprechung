package room

import (
	"besprechung/model"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
)

const (
	EventJoined  = "joined"
	EventLeft    = "left"
	EventWelcome = "welcome"
	EventSignal  = "signal"
)

const maxPeers = 6

type client struct {
	events chan model.Event
	token  string
}

type message struct {
	room  string
	from  string
	token string
	to    string
	data  json.RawMessage
	reply chan error
}

type member struct {
	room   string
	userID string
	events chan model.Event
	token  string
	reply  chan error
}

type countRequest struct {
	room  string
	reply chan int
}

type verifyRequest struct {
	room   string
	userId string
	token  string
	reply  chan error
}

type Hub struct {
	join   chan member
	leave  chan member
	count  chan countRequest
	send   chan message
	verify chan verifyRequest
	done   chan struct{}
}

func NewHub() *Hub {
	return &Hub{
		join:   make(chan member),
		leave:  make(chan member),
		count:  make(chan countRequest),
		send:   make(chan message),
		verify: make(chan verifyRequest),
		done:   make(chan struct{}),
	}
}

func (h *Hub) Run(ctx context.Context) {

	defer close(h.done)

	rooms := make(map[string]map[string]client)

	for {
		select {
		case m := <-h.join:
			if len(rooms[m.room]) >= maxPeers {
				m.reply <- model.ErrRoomFull
				continue
			}
			var userList []string
			for userId := range rooms[m.room] {
				userList = append(userList, userId)
			}

			m.events <- model.Event{Type: EventWelcome, UserID: m.userID, UserList: userList, Token: m.token}

			notify(rooms[m.room], model.Event{Type: EventJoined, UserID: m.userID})
			if rooms[m.room] == nil {
				rooms[m.room] = make(map[string]client)
			}
			rooms[m.room][m.userID] = client{events: m.events, token: m.token}
			m.reply <- nil

		case m := <-h.leave:
			ch, ok := rooms[m.room][m.userID]
			if !ok {
				continue // not in room, tunggu
			}
			delete(rooms[m.room], m.userID)
			close(ch.events)
			notify(rooms[m.room], model.Event{Type: EventLeft, UserID: m.userID})
			if len(rooms[m.room]) == 0 {
				delete(rooms, m.room)
			}
		case m := <-h.count:
			m.reply <- len(rooms[m.room])
		case m := <-h.send:
			if !authorized(rooms[m.room], m.from, m.token) {
				m.reply <- model.ErrUnauthorized
				continue
			}

			receiver, ok := rooms[m.room][m.to]

			if !ok {
				m.reply <- model.ErrNoPeer
				continue
			}

			select {
			case receiver.events <- model.Event{Type: EventSignal, UserID: m.from, Data: m.data}:
			default: // drop slow packets
			}

			m.reply <- nil

		case m := <-h.verify:
			if !authorized(rooms[m.room], m.userId, m.token) {
				m.reply <- model.ErrUnauthorized
				continue
			}
			m.reply <- nil
		case <-ctx.Done():
			for _, users := range rooms { // every room
				for _, c := range users { // every client in it
					close(c.events)
				}
			}
			return
		}
	}
}

func (h *Hub) Join(room string) (string, <-chan model.Event, error) {
	events := make(chan model.Event, 16)
	userId, token := rand.Text(), rand.Text()
	reply := make(chan error, 1)

	select {
	case h.join <- member{room: room, userID: userId, events: events, token: token, reply: reply}:
	case <-h.done:
		return "", nil, model.ErrClosed
	}
	if err := <-reply; err != nil {
		return "", nil, err
	}
	return userId, events, nil
}

func (h *Hub) Leave(room, userID string) {
	select {
	case h.leave <- member{room: room, userID: userID}:
	case <-h.done:
	}
}

func (h *Hub) Count(room string) int {
	reply := make(chan int, 1)
	select {
	case h.count <- countRequest{room: room, reply: reply}:
	case <-h.done:
		return 0
	}
	return <-reply
}

func (h *Hub) Send(room, from, token, to string, data json.RawMessage) error {
	reply := make(chan error, 1)
	select {
	case h.send <- message{room: room, from: from, to: to, data: data, token: token, reply: reply}:
	case <-h.done:
		return model.ErrClosed
	}
	return <-reply
}

func notify(users map[string]client, e model.Event) {
	for _, ch := range users {
		select {
		case ch.events <- e:
		default:
		}
	}
}

func (h *Hub) Verify(room, userId, token string) error {
	reply := make(chan error, 1)
	select {
	case h.verify <- verifyRequest{room: room, userId: userId, token: token, reply: reply}:
	case <-h.done:
		return model.ErrClosed
	}
	return <-reply
}

// helper
func authorized(users map[string]client, userID, token string) bool {
	c, ok := users[userID]
	return ok && subtle.ConstantTimeCompare([]byte(c.token), []byte(token)) == 1
}
