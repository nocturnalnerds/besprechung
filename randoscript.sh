for i in 1 2 3 4 5 6; do curl -sN "http://localhost:8080/rooms/full/events" > /dev/null & done
sleep 1
for i in 1 2 3; do curl -sN "https://localhost:8080/rooms/full/events" > /dev/null && sleep & done
curl -i "http://localhost:8080/rooms/full/events"