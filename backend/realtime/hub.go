package realtime

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"livepoll/database"
	"livepoll/models"
	"livepoll/services"
	"livepoll/utils"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = 30 * time.Second
)

type Client struct {
	hub     *Hub
	pollID  string
	voterID string
	isOwner bool
	conn    *websocket.Conn
	send    chan []byte
	closed  bool
}

// Hub maintains active WebSocket clients per poll and fans out Redis Pub/Sub updates.
type Hub struct {
	mu      sync.RWMutex
	clients map[string]map[*Client]bool
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]map[*Client]bool),
	}
}

// Run subscribes to poll-updates:* once, fans out messages to local clients,
// and runs the scheduled-close loop.
func (h *Hub) Run(ctx context.Context) {
	pattern := database.RedisKey("poll-updates:*")
	prefix := database.RedisKey("poll-updates:")
	pubsub := database.Redis.PSubscribe(ctx, pattern)
	defer pubsub.Close()

	go h.closingLoop(ctx)

	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			pollID := strings.TrimPrefix(msg.Channel, prefix)
			h.broadcast(ctx, pollID, []byte(msg.Payload))
		}
	}
}

func (h *Hub) closingLoop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c, cancel := context.WithTimeout(ctx, 5*time.Second)
			closedIDs, err := services.ProcessDueClosings(c)
			if err == nil {
				for _, pid := range closedIDs {
					_ = services.PublishEnvelope(c, pid, "closed", map[string]any{
						"poll_id": pid,
						"closed":  true,
					})
				}
			}
			cancel()
		}
	}
}

func (h *Hub) register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[c.pollID] == nil {
		h.clients[c.pollID] = make(map[*Client]bool)
	}
	h.clients[c.pollID][c] = true
}

func (h *Hub) unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if room, ok := h.clients[c.pollID]; ok {
		if _, exists := room[c]; exists {
			delete(room, c)
			if !c.closed {
				c.closed = true
				close(c.send)
			}
			if len(room) == 0 {
				delete(h.clients, c.pollID)
			}
		}
	}
}

func (h *Hub) safeSend(c *Client, msg []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if c.closed {
		return
	}
	select {
	case c.send <- msg:
	default:
	}
}

func (h *Hub) broadcast(ctx context.Context, pollID string, raw []byte) {
	h.mu.RLock()
	room := h.clients[pollID]
	if len(room) == 0 {
		h.mu.RUnlock()
		return
	}
	clients := make([]*Client, 0, len(room))
	for c := range room {
		clients = append(clients, c)
	}
	h.mu.RUnlock()

	var env struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err == nil && env.Type == "results" {
		h.broadcastResultsWithVisibility(ctx, pollID, raw, env.Data, clients)
		return
	}

	for _, c := range clients {
		h.safeSend(c, raw)
	}
}

func (h *Hub) broadcastResultsWithVisibility(ctx context.Context, pollID string, fullRaw []byte, dataRaw json.RawMessage, clients []*Client) {
	objID, err := bson.ObjectIDFromHex(pollID)
	if err != nil {
		return
	}
	qCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	var poll models.Poll
	if err := database.Polls().FindOne(qCtx, bson.M{"_id": objID}).Decode(&poll); err != nil {
		return
	}

	if poll.IsClosed() || poll.Settings.ResultsVisibility == models.VisibilityAlways {
		for _, c := range clients {
			h.safeSend(c, fullRaw)
		}
		return
	}

	var dataMap map[string]any
	_ = json.Unmarshal(dataRaw, &dataMap)
	hiddenPayload, _ := json.Marshal(map[string]any{
		"type": "results",
		"data": map[string]any{
			"poll_id":        pollID,
			"total_votes":    dataMap["total_votes"],
			"results_hidden": true,
		},
	})

	for _, c := range clients {
		allowed := c.isOwner
		if !allowed && poll.Settings.ResultsVisibility == models.VisibilityAfterVote && c.voterID != "" {
			allowed, _ = services.HasVoted(qCtx, &poll, c.voterID)
		}
		msg := hiddenPayload
		if allowed {
			msg = fullRaw
		}
		h.safeSend(c, msg)
	}
}

func AllowedOrigins() []string {
	raw := strings.TrimSpace(os.Getenv("FRONTEND_URL"))
	if raw == "" {
		return []string{"http://localhost:5173"}
	}
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimRight(strings.TrimSpace(p), "/"); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	if len(origins) == 0 {
		return []string{"http://localhost:5173"}
	}
	return origins
}

func newUpgrader() websocket.Upgrader {
	allowed := AllowedOrigins()
	return websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			origin := strings.TrimRight(r.Header.Get("Origin"), "/")
			for _, a := range allowed {
				if origin == a {
					return true
				}
			}
			return false
		},
	}
}

// ServeWS upgrades the request to a WebSocket for /ws/polls/:id.
func (h *Hub) ServeWS(c *gin.Context) {
	pollObjID, err := bson.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid poll id"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	var poll models.Poll
	err = database.Polls().FindOne(ctx, bson.M{"_id": pollObjID}).Decode(&poll)
	if err == mongo.ErrNoDocuments {
		c.JSON(404, gin.H{"error": "poll not found"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	counts, totalVotes, err := services.GetResults(ctx, &poll)
	if err != nil {
		c.JSON(500, gin.H{"error": "server error"})
		return
	}

	voterID := strings.TrimSpace(c.Query("voter_id"))
	isOwner := false
	if ticket := strings.TrimSpace(c.Query("ticket")); ticket != "" {
		if uid, err := database.Redis.GetDel(ctx, database.RedisKey("ws:ticket:"+ticket)).Result(); err == nil && uid == poll.OwnerID.Hex() {
			isOwner = true
		}
	} else if authH := c.GetHeader("Authorization"); strings.HasPrefix(authH, "Bearer ") {
		if uid, err := utils.ParseToken(strings.TrimPrefix(authH, "Bearer ")); err == nil && uid == poll.OwnerID.Hex() {
			isOwner = true
		}
	}

	canSee := poll.IsClosed() || isOwner || poll.Settings.ResultsVisibility == models.VisibilityAlways
	if !canSee && poll.Settings.ResultsVisibility == models.VisibilityAfterVote && voterID != "" {
		canSee, _ = services.HasVoted(ctx, &poll, voterID)
	}

	upgrader := newUpgrader()
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Println("ws upgrade failed:", err)
		return
	}

	client := &Client{
		hub:     h,
		pollID:  poll.ID.Hex(),
		voterID: voterID,
		isOwner: isOwner,
		conn:    conn,
		send:    make(chan []byte, 16),
	}
	h.register(client)

	data := map[string]any{
		"poll_id":        client.pollID,
		"total_votes":    totalVotes,
		"results_hidden": !canSee,
		"closed":         poll.IsClosed(),
	}
	if canSee {
		data["counts"] = counts
		if poll.Type == models.PollTypeRating {
			data["average"] = services.RatingAverage(counts, totalVotes)
		}
	}
	if initial, err := json.Marshal(map[string]any{
		"type": "results",
		"data": data,
	}); err == nil {
		client.send <- initial
	}

	go client.writePump()
	go client.readPump()
}

func (c *Client) readPump() {
	defer func() {
		c.hub.unregister(c)
		c.conn.Close()
	}()
	c.conn.SetReadLimit(512)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			break
		}
	}
}

// writePump is the single writer goroutine for this WebSocket connection.
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
