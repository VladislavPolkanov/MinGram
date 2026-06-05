package main

import (
    "database/sql"
    "log"
    _ "modernc.org/sqlite"
    "golang.org/x/crypto/bcrypt"
)

var db *sql.DB

func initDB() {
    var err error
    db, err = sql.Open("sqlite", "./minigram.db")
    if err != nil {
        log.Fatal(err)
    }

    queries := []string{
        `CREATE TABLE IF NOT EXISTS users (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            login TEXT UNIQUE NOT NULL,
            password TEXT NOT NULL,
            name TEXT NOT NULL,
            created_at DATETIME DEFAULT CURRENT_TIMESTAMP
        )`,
        `CREATE TABLE IF NOT EXISTS contacts (
            user_id INTEGER,
            contact_id INTEGER,
            created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
            PRIMARY KEY (user_id, contact_id),
            FOREIGN KEY(user_id) REFERENCES users(id),
            FOREIGN KEY(contact_id) REFERENCES users(id)
        )`,
        `CREATE TABLE IF NOT EXISTS chats (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            name TEXT,
            is_group BOOLEAN DEFAULT 0,
            admin_id INTEGER,
            created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
            FOREIGN KEY(admin_id) REFERENCES users(id)
        )`,
        `CREATE TABLE IF NOT EXISTS chat_participants (
            chat_id INTEGER,
            user_id INTEGER,
            PRIMARY KEY (chat_id, user_id),
            FOREIGN KEY(chat_id) REFERENCES chats(id),
            FOREIGN KEY(user_id) REFERENCES users(id)
        )`,
        `CREATE TABLE IF NOT EXISTS messages (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            chat_id INTEGER,
            from_user_id INTEGER,
            text TEXT,
            status TEXT DEFAULT 'sent',
            created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
            FOREIGN KEY(chat_id) REFERENCES chats(id),
            FOREIGN KEY(from_user_id) REFERENCES users(id)
        )`,
    }
    for _, q := range queries {
        if _, err := db.Exec(q); err != nil {
            log.Fatal(err)
        }
    }

    // Миграция: добавить колонку admin_id, если её нет
    var hasAdmin bool
    row := db.QueryRow("PRAGMA table_info(chats)")
    for row.Scan(); ; {
        var cid, notnull, pk int
        var name, ctype, dflt string
        if err := row.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
            break
        }
        if name == "admin_id" {
            hasAdmin = true
            break
        }
    }
    if !hasAdmin {
        db.Exec("ALTER TABLE chats ADD COLUMN admin_id INTEGER REFERENCES users(id)")
    }

    // Тестовые данные
    var count int
    db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
    if count == 0 {
        hashPass, _ := bcrypt.GenerateFromPassword([]byte("pass"), bcrypt.DefaultCost)
        db.Exec("INSERT INTO users (login, password, name) VALUES (?, ?, ?)", "alice", string(hashPass), "Alice")
        db.Exec("INSERT INTO users (login, password, name) VALUES (?, ?, ?)", "bob", string(hashPass), "Bob")
        db.Exec("INSERT INTO users (login, password, name) VALUES (?, ?, ?)", "carol", string(hashPass), "Carol")

        var aliceID, bobID, carolID int
        db.QueryRow("SELECT id FROM users WHERE login='alice'").Scan(&aliceID)
        db.QueryRow("SELECT id FROM users WHERE login='bob'").Scan(&bobID)
        db.QueryRow("SELECT id FROM users WHERE login='carol'").Scan(&carolID)
        db.Exec("INSERT INTO contacts (user_id, contact_id) VALUES (?, ?)", aliceID, bobID)
        db.Exec("INSERT INTO contacts (user_id, contact_id) VALUES (?, ?)", bobID, aliceID)
        db.Exec("INSERT INTO contacts (user_id, contact_id) VALUES (?, ?)", aliceID, carolID)
        db.Exec("INSERT INTO contacts (user_id, contact_id) VALUES (?, ?)", carolID, aliceID)

        // Личный чат alice-bob
        res, _ := db.Exec("INSERT INTO chats (is_group) VALUES (0)")
        chatID, _ := res.LastInsertId()
        db.Exec("INSERT INTO chat_participants (chat_id, user_id) VALUES (?, ?)", chatID, aliceID)
        db.Exec("INSERT INTO chat_participants (chat_id, user_id) VALUES (?, ?)", chatID, bobID)

        // Групповой чат "Команда" с админом alice
        res, _ = db.Exec("INSERT INTO chats (name, is_group, admin_id) VALUES (?, ?, ?)", "Команда", 1, aliceID)
        groupID, _ := res.LastInsertId()
        db.Exec("INSERT INTO chat_participants (chat_id, user_id) VALUES (?, ?)", groupID, aliceID)
        db.Exec("INSERT INTO chat_participants (chat_id, user_id) VALUES (?, ?)", groupID, bobID)
        db.Exec("INSERT INTO chat_participants (chat_id, user_id) VALUES (?, ?)", groupID, carolID)

        db.Exec("INSERT INTO messages (chat_id, from_user_id, text, status) VALUES (?, ?, ?, ?)", chatID, aliceID, "Привет, Боб!", "read")
        db.Exec("INSERT INTO messages (chat_id, from_user_id, text, status) VALUES (?, ?, ?, ?)", groupID, aliceID, "Всем привет в группе!", "read")
    }
}

func getUserByLogin(login string) (*User, error) {
    var u User
    row := db.QueryRow("SELECT id, login, password, name, created_at FROM users WHERE login = ?", login)
    err := row.Scan(&u.ID, &u.Login, &u.Password, &u.Name, &u.CreatedAt)
    if err != nil {
        return nil, err
    }
    return &u, nil
}

func getUserByID(id int) (*User, error) {
    var u User
    row := db.QueryRow("SELECT id, login, name, created_at FROM users WHERE id = ?", id)
    err := row.Scan(&u.ID, &u.Login, &u.Name, &u.CreatedAt)
    if err != nil {
        return nil, err
    }
    return &u, nil
}

func createUser(login, password, name string) error {
    hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
    _, err := db.Exec("INSERT INTO users (login, password, name) VALUES (?, ?, ?)", login, string(hash), name)
    return err
}

func updateUserProfile(userID int, name, newPassword string) error {
    if newPassword != "" {
        hash, _ := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
        _, err := db.Exec("UPDATE users SET name = ?, password = ? WHERE id = ?", name, string(hash), userID)
        return err
    }
    _, err := db.Exec("UPDATE users SET name = ? WHERE id = ?", name, userID)
    return err
}