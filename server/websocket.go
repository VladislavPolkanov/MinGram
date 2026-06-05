package main

import (
    "encoding/json"
    "fmt"
    "log"
    "net/http"
    "sync"
    "time"

    "github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
    CheckOrigin: func(r *http.Request) bool { return true },
}

type Client struct {
    conn   *websocket.Conn
    userID int
    send   chan []byte
}

type Hub struct {
    clients    map[int]map[*Client]bool
    broadcast  chan []byte
    register   chan *Client
    unregister chan *Client
    mu         sync.RWMutex
}

var hub = &Hub{
    clients:    make(map[int]map[*Client]bool),
    broadcast:  make(chan []byte),
    register:   make(chan *Client),
    unregister: make(chan *Client),
}

func (h *Hub) run() {
    for {
        select {
        case client := <-h.register:
            h.mu.Lock()
            if _, ok := h.clients[client.userID]; !ok {
                h.clients[client.userID] = make(map[*Client]bool)
            }
            h.clients[client.userID][client] = true
            h.mu.Unlock()

        case client := <-h.unregister:
            h.mu.Lock()
            if clients, ok := h.clients[client.userID]; ok {
                if _, ok := clients[client]; ok {
                    delete(clients, client)
                    close(client.send)
                    if len(clients) == 0 {
                        delete(h.clients, client.userID)
                    }
                }
            }
            h.mu.Unlock()

        case message := <-h.broadcast:
            h.mu.RLock()
            var payload map[string]interface{}
            json.Unmarshal(message, &payload)
            targetUserID, hasTarget := payload["target_user_id"].(float64)
            if hasTarget {
                uid := int(targetUserID)
                if clients, ok := h.clients[uid]; ok {
                    for cl := range clients {
                        select {
                        case cl.send <- message:
                        default:
                            close(cl.send)
                            delete(clients, cl)
                        }
                    }
                }
            } else if targetChatID, ok := payload["target_chat_id"].(float64); ok {
                chatID := int(targetChatID)
                rows, err := db.Query("SELECT user_id FROM chat_participants WHERE chat_id = ?", chatID)
                if err == nil {
                    defer rows.Close()
                    for rows.Next() {
                        var uid int
                        rows.Scan(&uid)
                        if clients, ok := h.clients[uid]; ok {
                            for cl := range clients {
                                select {
                                case cl.send <- message:
                                default:
                                }
                            }
                        }
                    }
                }
            }
            h.mu.RUnlock()
        }
    }
}

func wsHandler(w http.ResponseWriter, r *http.Request) {
    uidStr := r.URL.Query().Get("uid")
    if uidStr == "" {
        http.Error(w, "unauthorized", http.StatusUnauthorized)
        return
    }
    var userID int
    if _, err := fmt.Sscan(uidStr, &userID); err != nil {
        http.Error(w, "bad user id", http.StatusBadRequest)
        return
    }
    conn, err := upgrader.Upgrade(w, r, nil)
    if err != nil {
        log.Println(err)
        return
    }
    client := &Client{conn: conn, userID: userID, send: make(chan []byte, 256)}
    hub.register <- client

    go client.writePump()
    go client.readPump()
}

func (c *Client) writePump() {
    defer func() {
        c.conn.Close()
    }()
    for msg := range c.send {
        err := c.conn.WriteMessage(websocket.TextMessage, msg)
        if err != nil {
            break
        }
    }
}

func (c *Client) readPump() {
    defer func() {
        hub.unregister <- c
        c.conn.Close()
    }()
    for {
        _, message, err := c.conn.ReadMessage()
        if err != nil {
            break
        }
        var data map[string]interface{}
        if err := json.Unmarshal(message, &data); err != nil {
            continue
        }
        switch data["type"] {
        case "typing":
            chatID := int(data["chat_id"].(float64))
            userID := c.userID
            isTyping := data["is_typing"].(bool)
            event := map[string]interface{}{
                "type":           "typing",
                "chat_id":        chatID,
                "user_id":        userID,
                "is_typing":      isTyping,
                "target_chat_id": chatID,
            }
            eventJSON, _ := json.Marshal(event)
            hub.broadcast <- eventJSON
        case "message_read":
            msgID := int(data["msg_id"].(float64))
            db.Exec("UPDATE messages SET status = 'read' WHERE id = ?", msgID)
            var chatID, fromUserID int
            db.QueryRow("SELECT chat_id, from_user_id FROM messages WHERE id = ?", msgID).Scan(&chatID, &fromUserID)
            statusMsg := map[string]interface{}{
                "type":           "status",
                "msg_id":         msgID,
                "status":         "read",
                "target_user_id": fromUserID,
            }
            statusJSON, _ := json.Marshal(statusMsg)
            hub.broadcast <- statusJSON
        case "new_message":
            chatID := int(data["chat_id"].(float64))
            text := data["text"].(string)
            fromUserID := c.userID
            res, _ := db.Exec("INSERT INTO messages (chat_id, from_user_id, text, status) VALUES (?, ?, ?, 'sent')", chatID, fromUserID, text)
            msgID, _ := res.LastInsertId()
            var fromName string
            db.QueryRow("SELECT name FROM users WHERE id = ?", fromUserID).Scan(&fromName)
            msg := Message{
                ID:         int(msgID),
                ChatID:     chatID,
                FromUserID: fromUserID,
                FromName:   fromName,
                Text:       text,
                Status:     "sent",
                CreatedAt:  time.Now(),
            }
            msgJSON, _ := json.Marshal(map[string]interface{}{
                "type":           "new_message",
                "message":        msg,
                "target_chat_id": chatID,
            })
            hub.broadcast <- msgJSON
        }
    }
}