package room

const (
	EventJoined = "joined"
	EventLeft   = "left"
)

type Event struct {
	Type     string   `json:"type"`
	UserID   string   `json:"useId"`
}

type member struct {
	room   string
	userID string
	events chan Event
}

type countRequest struct {
	room  string
	reply chan int
}

type Hub struct {
	join  chan member
	leave chan member
	count chan countRequest
}

func NewHub() *Hub {
	return &Hub{
		join:  make(chan member),
		leave: make(chan member),
		count: make(chan countRequest),
	}
}

func (h *Hub) Run() {
	rooms := make(map[string]map[string]chan Event)

	for {
		select {
		case m := <-h.join:
			notify(rooms[m.room], Event{Type: EventJoined, UserID: m.userID})
			if rooms[m.room] == nil {
				rooms[m.room] = make(map[string]chan Event)
			}
			rooms[m.room][m.userID] = m.events
		case m := <-h.leave:
			ch, ok := rooms[m.room][m.userID]
			if !ok {
				continue // not in room, tunggu
			}
			delete(rooms[m.room], m.userID)
			close(ch)
			notify(rooms[m.room], Event{Type: EventLeft, UserID: m.userID})
			if len(rooms[m.room]) == 0 {
				delete(rooms, m.room)
			}
		case m := <-h.count:
			m.reply <- len(rooms[m.room])
		}
	}
}

func (h *Hub) Join(room, userID string) <-chan Event {
	events := make(chan Event, 16)
	h.join <- member{room: room, userID: userID, events: events}
	return events
}

func (h *Hub) Leave(room, userID string) {
	h.leave <- member{room: room, userID: userID}
}

func (h *Hub) Count(room string) int {
	reply := make(chan int)
	h.count <- countRequest{room: room, reply: reply}
	return <-reply
}

func notify(users map[string]chan Event, e Event) {
	for _, ch := range users {
		select {
		case ch <- e:
		default:
		}
	}
}
