package room

import (
	"besprechung/model"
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
}

type countRequest struct {
	room  string
	reply chan int
}

type Hub struct {
	join  chan member
	leave chan member
	count chan countRequest
	send  chan message
}

func NewHub() *Hub {
	return &Hub{
		join:  make(chan member),
		leave: make(chan member),
		count: make(chan countRequest),
		send:  make(chan message),
	}
}

func (h *Hub) Run() {
	rooms := make(map[string]map[string]client)

	for {
		select {
		case m := <-h.join:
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
			if sender, ok := rooms[m.room][m.from]; !ok || subtle.ConstantTimeCompare([]byte(sender.token), []byte(m.token)) != 1 {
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
			default: // receiver is too slow: drop it
			}

			m.reply <- nil
		}
	}
}

func (h *Hub) Join(room string) (string, <-chan model.Event) {
	events := make(chan model.Event, 16) // max 16 event buffer, mahal server cok
	userId := rand.Text()
	token := rand.Text()
	h.join <- member{room: room, userID: userId, events: events, token: token}
	return userId, events
}

func (h *Hub) Leave(room, userID string) {
	h.leave <- member{room: room, userID: userID}
}

func (h *Hub) Count(room string) int {
	reply := make(chan int)
	h.count <- countRequest{room: room, reply: reply}
	return <-reply
}

func (h *Hub) Send(room, from, token, to string, data json.RawMessage) error {
	reply := make(chan error, 1)
	h.send <- message{room: room, from: from, to: to, data: data, token: token, reply: reply}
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
