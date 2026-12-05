package room

import (
	"besprechung/model"
	"crypto/rand"
	"encoding/json"
)

const (
	EventJoined  = "joined"
	EventLeft    = "left"
	EventWelcome = "welcome"
	EventSignal  = "signal"
)

type message struct {
	room string
	from string
	to   string
	data json.RawMessage
}

type member struct {
	room   string
	userID string
	events chan model.Event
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
	rooms := make(map[string]map[string]chan model.Event)

	for {
		select {
		case m := <-h.join:
			var userList []string
			for userId := range rooms[m.room] {
				userList = append(userList, userId)
			}

			m.events <- model.Event{Type: EventWelcome, UserID: m.userID, UserList: userList}

			notify(rooms[m.room], model.Event{Type: EventJoined, UserID: m.userID})
			if rooms[m.room] == nil {
				rooms[m.room] = make(map[string]chan model.Event)
			}
			rooms[m.room][m.userID] = m.events
		case m := <-h.leave:
			ch, ok := rooms[m.room][m.userID]
			if !ok {
				continue // not in room, tunggu
			}
			delete(rooms[m.room], m.userID)
			close(ch)
			notify(rooms[m.room], model.Event{Type: EventLeft, UserID: m.userID})
			if len(rooms[m.room]) == 0 {
				delete(rooms, m.room)
			}
		case m := <-h.count:
			m.reply <- len(rooms[m.room])
		case m := <-h.send:
			if _, ok := rooms[m.room][m.from]; !ok {
				continue
			}

			ch, ok := rooms[m.room][m.to]

			if !ok {
				continue
			}

			select {
			case ch <- model.Event{Type: EventSignal, UserID: m.from, Data: m.data}:
			default: // receiver is too slow: drop it
			}
		}
	}
}

func (h *Hub) Join(room string) (string, <-chan model.Event) {
	events := make(chan model.Event, 16) // limit 16 concurrent, server mahal jancok
	userId := rand.Text()
	h.join <- member{room: room, userID: userId, events: events}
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

func (h *Hub) Send(room, from, to string, data json.RawMessage) {
	h.send <- message{room: room, from: from, to: to, data: data}
}

func notify(users map[string]chan model.Event, e model.Event) {
	for _, ch := range users {
		select {
		case ch <- e:
		default:
		}
	}
}
