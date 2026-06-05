package main

import (
    "encoding/json"
    "net/http"
    "strconv"

    "golang.org/x/crypto/bcrypt"
)

func enableCORS(w http.ResponseWriter) {
    w.Header().Set("Access-Control-Allow-Origin", "*")
    w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
    w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

func authMiddleware(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        enableCORS(w)
        if r.Method == "OPTIONS" {
            w.WriteHeader(http.StatusOK)
            return
        }
        next(w, r)
    }
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    if r.Method != "POST" {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }
    var creds struct {
        Login    string `json:"login"`
        Password string `json:"password"`
    }
    json.NewDecoder(r.Body).Decode(&creds)
    user, err := getUserByLogin(creds.Login)
    if err != nil || bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(creds.Password)) != nil {
        w.WriteHeader(http.StatusUnauthorized)
        json.NewEncoder(w).Encode(map[string]string{"error": "invalid credentials"})
        return
    }
    json.NewEncoder(w).Encode(map[string]interface{}{
        "user_id": user.ID,
        "name":    user.Name,
        "login":   user.Login,
    })
}

func registerHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    if r.Method != "POST" {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }
    var req struct {
        Login    string `json:"login"`
        Password string `json:"password"`
        Name     string `json:"name"`
    }
    json.NewDecoder(r.Body).Decode(&req)
    err := createUser(req.Login, req.Password, req.Name)
    if err != nil {
        w.WriteHeader(http.StatusConflict)
        json.NewEncoder(w).Encode(map[string]string{"error": "user exists"})
        return
    }
    w.WriteHeader(http.StatusCreated)
    json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func profileHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    userIDStr := r.URL.Query().Get("user_id")
    userID, _ := strconv.Atoi(userIDStr)
    if r.Method == "GET" {
        user, _ := getUserByID(userID)
        json.NewEncoder(w).Encode(map[string]interface{}{
            "id":    user.ID,
            "login": user.Login,
            "name":  user.Name,
        })
    } else if r.Method == "PUT" {
        var req struct {
            Name     string `json:"name"`
            Password string `json:"password"`
        }
        json.NewDecoder(r.Body).Decode(&req)
        updateUserProfile(userID, req.Name, req.Password)
        json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
    }
}

func contactsHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    userIDStr := r.URL.Query().Get("user_id")
    userID, _ := strconv.Atoi(userIDStr)
    if r.Method == "GET" {
        rows, _ := db.Query(`SELECT u.id, u.login, u.name FROM contacts c JOIN users u ON c.contact_id = u.id WHERE c.user_id = ?`, userID)
        defer rows.Close()
        var contacts []User
        for rows.Next() {
            var u User
            rows.Scan(&u.ID, &u.Login, &u.Name)
            contacts = append(contacts, u)
        }
        json.NewEncoder(w).Encode(contacts)
    } else if r.Method == "POST" {
        var req struct{ ContactLogin string `json:"contact_login"` }
        json.NewDecoder(r.Body).Decode(&req)
        var contactID int
        db.QueryRow("SELECT id FROM users WHERE login = ?", req.ContactLogin).Scan(&contactID)
        if contactID == 0 {
            http.Error(w, "user not found", http.StatusNotFound)
            return
        }
        db.Exec("INSERT OR IGNORE INTO contacts (user_id, contact_id) VALUES (?, ?)", userID, contactID)
        json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
    } else if r.Method == "DELETE" {
        var req struct{ ContactID int `json:"contact_id"` }
        json.NewDecoder(r.Body).Decode(&req)
        db.Exec("DELETE FROM contacts WHERE user_id = ? AND contact_id = ?", userID, req.ContactID)
        json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
    }
}

func chatsHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    userIDStr := r.URL.Query().Get("user_id")
    userID, _ := strconv.Atoi(userIDStr)
    if r.Method == "GET" {
        rows, _ := db.Query(`SELECT c.id, c.name, c.is_group FROM chats c 
            JOIN chat_participants p ON c.id = p.chat_id WHERE p.user_id = ?`, userID)
        defer rows.Close()
        type ChatInfo struct {
            ID      int    `json:"id"`
            Name    string `json:"name"`
            IsGroup bool   `json:"is_group"`
        }
        var chats []ChatInfo
        for rows.Next() {
            var ch ChatInfo
            rows.Scan(&ch.ID, &ch.Name, &ch.IsGroup)
            chats = append(chats, ch)
        }
        json.NewEncoder(w).Encode(chats)
    } else if r.Method == "POST" {
        var req struct {
            Name      string `json:"name"`
            UserIDs   []int  `json:"user_ids"`
            CreatorID int    `json:"creator_id"`
        }
        json.NewDecoder(r.Body).Decode(&req)

        // Для личного чата проверяем существование
        if req.Name == "" && len(req.UserIDs) == 2 {
            var existingChatID int
            query := `
                SELECT c.id FROM chats c
                JOIN chat_participants p1 ON c.id = p1.chat_id
                JOIN chat_participants p2 ON c.id = p2.chat_id
                WHERE c.is_group = 0 
                  AND p1.user_id = ? AND p2.user_id = ?
            `
            err := db.QueryRow(query, req.UserIDs[0], req.UserIDs[1]).Scan(&existingChatID)
            if err == nil {
                json.NewEncoder(w).Encode(map[string]interface{}{"chat_id": existingChatID})
                return
            }
        }

        isGroup := req.Name != ""
        var adminID interface{}
        if isGroup {
            adminID = req.CreatorID
        } else {
            adminID = nil
        }
        res, err := db.Exec("INSERT INTO chats (name, is_group, admin_id) VALUES (?, ?, ?)", req.Name, isGroup, adminID)
        if err != nil {
            http.Error(w, err.Error(), http.StatusInternalServerError)
            return
        }
        chatID, _ := res.LastInsertId()
        for _, uid := range req.UserIDs {
            db.Exec("INSERT INTO chat_participants (chat_id, user_id) VALUES (?, ?)", chatID, uid)
        }
        json.NewEncoder(w).Encode(map[string]interface{}{"chat_id": chatID})
    }
}

func messagesHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    chatIDStr := r.URL.Query().Get("chat_id")
    chatID, _ := strconv.Atoi(chatIDStr)
    if r.Method == "GET" {
        rows, _ := db.Query(`SELECT m.id, m.from_user_id, u.name, m.text, m.status, m.created_at 
            FROM messages m JOIN users u ON m.from_user_id = u.id WHERE m.chat_id = ? ORDER BY m.created_at ASC`, chatID)
        defer rows.Close()
        var messages []Message
        for rows.Next() {
            var m Message
            rows.Scan(&m.ID, &m.FromUserID, &m.FromName, &m.Text, &m.Status, &m.CreatedAt)
            m.ChatID = chatID
            messages = append(messages, m)
        }
        json.NewEncoder(w).Encode(messages)
    }
}

func searchHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    userIDStr := r.URL.Query().Get("user_id")
    userID, _ := strconv.Atoi(userIDStr)
    query := r.URL.Query().Get("q")
    if query == "" {
        w.WriteHeader(http.StatusBadRequest)
        return
    }
    rows, _ := db.Query(`
        SELECT m.id, m.chat_id, m.from_user_id, u.name, m.text, m.status, m.created_at 
        FROM messages m 
        JOIN users u ON m.from_user_id = u.id
        JOIN chat_participants p ON m.chat_id = p.chat_id
        WHERE p.user_id = ? AND m.text LIKE ?
        ORDER BY m.created_at DESC
        LIMIT 50`, userID, "%"+query+"%")
    defer rows.Close()
    var results []Message
    for rows.Next() {
        var m Message
        rows.Scan(&m.ID, &m.ChatID, &m.FromUserID, &m.FromName, &m.Text, &m.Status, &m.CreatedAt)
        results = append(results, m)
    }
    json.NewEncoder(w).Encode(results)
}

func chatParticipantsHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    chatIDStr := r.URL.Query().Get("chat_id")
    chatID, _ := strconv.Atoi(chatIDStr)
    rows, err := db.Query("SELECT user_id FROM chat_participants WHERE chat_id = ?", chatID)
    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }
    defer rows.Close()
    var participants []int
    for rows.Next() {
        var uid int
        rows.Scan(&uid)
        participants = append(participants, uid)
    }
    json.NewEncoder(w).Encode(participants)
}

func deleteChatHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    if r.Method != "DELETE" {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }
    chatIDStr := r.URL.Query().Get("chat_id")
    userIDStr := r.URL.Query().Get("user_id")
    chatID, _ := strconv.Atoi(chatIDStr)
    userID, _ := strconv.Atoi(userIDStr)

    var exists bool
    db.QueryRow("SELECT 1 FROM chat_participants WHERE chat_id = ? AND user_id = ?", chatID, userID).Scan(&exists)
    if !exists {
        http.Error(w, "Forbidden", http.StatusForbidden)
        return
    }

    tx, _ := db.Begin()
    tx.Exec("DELETE FROM messages WHERE chat_id = ?", chatID)
    tx.Exec("DELETE FROM chat_participants WHERE chat_id = ?", chatID)
    tx.Exec("DELETE FROM chats WHERE id = ?", chatID)
    tx.Commit()

    json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func addGroupMemberHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    if r.Method != "POST" {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }
    var req struct {
        ChatID      int `json:"chat_id"`
        UserID      int `json:"user_id"`
        RequesterID int `json:"requester_id"`
    }
    json.NewDecoder(r.Body).Decode(&req)

    // Проверка, что requester является админом
    var adminID int
    db.QueryRow("SELECT admin_id FROM chats WHERE id = ?", req.ChatID).Scan(&adminID)
    if adminID != req.RequesterID {
        http.Error(w, "Forbidden: only admin can add members", http.StatusForbidden)
        return
    }

    _, err := db.Exec("INSERT INTO chat_participants (chat_id, user_id) VALUES (?, ?)", req.ChatID, req.UserID)
    if err != nil {
        http.Error(w, err.Error(), http.StatusConflict)
        return
    }
    json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func removeGroupMemberHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    if r.Method != "DELETE" {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }
    var req struct {
        ChatID      int `json:"chat_id"`
        UserID      int `json:"user_id"`
        RequesterID int `json:"requester_id"`
    }
    json.NewDecoder(r.Body).Decode(&req)

    var adminID int
    db.QueryRow("SELECT admin_id FROM chats WHERE id = ?", req.ChatID).Scan(&adminID)

    // Участник может выйти сам, админ может удалить любого
    if req.UserID == req.RequesterID {
        db.Exec("DELETE FROM chat_participants WHERE chat_id = ? AND user_id = ?", req.ChatID, req.UserID)
        json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
        return
    }
    if adminID != req.RequesterID {
        http.Error(w, "Forbidden: only admin can remove members", http.StatusForbidden)
        return
    }
    db.Exec("DELETE FROM chat_participants WHERE chat_id = ? AND user_id = ?", req.ChatID, req.UserID)
    json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func profileByLoginHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    login := r.URL.Query().Get("login")
    var user User
    err := db.QueryRow("SELECT id, login, name FROM users WHERE login = ?", login).Scan(&user.ID, &user.Login, &user.Name)
    if err != nil {
        http.Error(w, "not found", http.StatusNotFound)
        return
    }
    json.NewEncoder(w).Encode(user)
}

func groupInfoHandler(w http.ResponseWriter, r *http.Request) {
    enableCORS(w)
    chatIDStr := r.URL.Query().Get("chat_id")
    chatID, _ := strconv.Atoi(chatIDStr)
    var adminID int
    var groupName string
    db.QueryRow("SELECT admin_id, name FROM chats WHERE id = ?", chatID).Scan(&adminID, &groupName)
    rows, _ := db.Query("SELECT user_id FROM chat_participants WHERE chat_id = ?", chatID)
    defer rows.Close()
    var members []int
    for rows.Next() {
        var uid int
        rows.Scan(&uid)
        members = append(members, uid)
    }
    json.NewEncoder(w).Encode(map[string]interface{}{
        "group_name": groupName,
        "admin_id":   adminID,
        "members":    members,
    })
}