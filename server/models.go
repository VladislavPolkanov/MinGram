package main

import "time"

type User struct {
    ID        int       `json:"id"`
    Login     string    `json:"login"`
    Password  string    `json:"-"`          // не отправляем клиенту
    Name      string    `json:"name"`
    CreatedAt time.Time `json:"created_at"`
}

type Contact struct {
    UserID    int       `json:"user_id"`
    ContactID int       `json:"contact_id"`
    Contact   *User     `json:"contact,omitempty"`
    CreatedAt time.Time `json:"created_at"`
}

type Chat struct {
    ID        int       `json:"id"`
    Name      string    `json:"name"`      // для группы; для личных чатов = ""
    IsGroup   bool      `json:"is_group"`
    CreatedAt time.Time `json:"created_at"`
}

type ChatParticipant struct {
    ChatID int `json:"chat_id"`
    UserID int `json:"user_id"`
}

type Message struct {
    ID         int       `json:"id"`
    ChatID     int       `json:"chat_id"`
    FromUserID int       `json:"from_user_id"`
    FromName   string    `json:"from_name"`
    Text       string    `json:"text"`
    Status     string    `json:"status"`    // sent, delivered, read
    CreatedAt  time.Time `json:"created_at"`
}

type TypingEvent struct {
    ChatID   int  `json:"chat_id"`
    UserID   int  `json:"user_id"`
    IsTyping bool `json:"is_typing"`
}