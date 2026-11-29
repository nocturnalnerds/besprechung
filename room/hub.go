package room

type member struct {
	room   string
	userID string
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
	rooms := make(map[string]map[string]bool)

	for {
		select {
		case m := <-h.join:
			if rooms[m.room] == nil {
				rooms[m.room] = make(map[string]bool)
			}
			rooms[m.room][m.userID] = true
		case m := <-h.leave:
			delete(rooms[m.room], m.userID)
			if len(rooms[m.room]) == 0 {
				delete(rooms, m.room)
			}
		case m := <-h.count:
			m.reply <- len(rooms[m.room])
		}
	}
}

func (h *Hub) Join(room, userID string) {
	h.join <- member{room: room, userID: userID}
}

func (h *Hub) Leave(room, userID string) {
	h.leave <- member{room: room, userID: userID}
}

func (h *Hub) Count(room string) int {
	reply := make(chan int)
	h.count <- countRequest{room: room, reply: reply}
	return <-reply
}
