package main

import (
    "fmt"
    "log"
    "net/http"
)

func main() {
    initDB()
    go hub.run()

    http.HandleFunc("/api/login", loginHandler)
    http.HandleFunc("/api/register", registerHandler)
    http.HandleFunc("/api/profile", authMiddleware(profileHandler))
    http.HandleFunc("/api/contacts", authMiddleware(contactsHandler))
    http.HandleFunc("/api/chats", authMiddleware(chatsHandler))
    http.HandleFunc("/api/messages", authMiddleware(messagesHandler))
    http.HandleFunc("/api/search", authMiddleware(searchHandler))
    http.HandleFunc("/api/chat_participants", authMiddleware(chatParticipantsHandler))
    http.HandleFunc("/api/chat/delete", authMiddleware(deleteChatHandler))
    http.HandleFunc("/api/group/add_member", authMiddleware(addGroupMemberHandler))
    http.HandleFunc("/api/group/remove_member", authMiddleware(removeGroupMemberHandler))
    http.HandleFunc("/api/user_by_login", authMiddleware(profileByLoginHandler))
    http.HandleFunc("/api/group/info", authMiddleware(groupInfoHandler))
    http.HandleFunc("/ws", wsHandler)

    fs := http.FileServer(http.Dir("../static"))
    http.Handle("/", fs)

    fmt.Println("Сервер запущен на http://localhost:8080")
    log.Fatal(http.ListenAndServe(":8080", nil))
}