// Глобальные переменные
let currentUserId = null;
let currentUserName = null;
let currentChat = null;
let ws = null;
let typingTimeout = null;
let unreadCounts = {};

// DOM элементы
const authDiv = document.getElementById('auth');
const appDiv = document.getElementById('app');
const userNameSpan = document.getElementById('userName');
const chatsListDiv = document.getElementById('chatsList');
const contactsListDiv = document.getElementById('contactsList');
const messagesDiv = document.getElementById('messages');
const chatNameSpan = document.getElementById('chatName');
const messageInput = document.getElementById('messageText');
const searchInput = document.getElementById('searchInput');
const typingIndicator = document.getElementById('typingIndicator');
const deleteChatBtn = document.getElementById('deleteChatBtn');
const groupSettingsBtn = document.getElementById('groupSettingsBtn');
const createGroupBtn = document.getElementById('createGroupBtn');

async function apiCall(endpoint, method, body) {
    const res = await fetch(`/api/${endpoint}`, {
        method,
        headers: { 'Content-Type': 'application/json' },
        body: body ? JSON.stringify(body) : undefined
    });
    if (!res.ok) throw new Error(await res.text());
    return res.json();
}

// Аутентификация
document.getElementById('loginBtn').onclick = async () => {
    const login = document.getElementById('login').value;
    const password = document.getElementById('password').value;
    try {
        const data = await apiCall('login', 'POST', { login, password });
        currentUserId = data.user_id;
        currentUserName = data.name;
        startApp();
    } catch(e) {
        document.getElementById('authError').innerText = 'Ошибка входа';
    }
};

document.getElementById('registerBtn').onclick = async () => {
    const login = document.getElementById('login').value;
    const password = document.getElementById('password').value;
    try {
        await apiCall('register', 'POST', { login, password, name: login });
        alert('Регистрация успешна');
    } catch(e) { alert('Ошибка'); }
};

function startApp() {
    authDiv.classList.add('hidden');
    appDiv.classList.remove('hidden');
    userNameSpan.innerText = currentUserName;
    connectWebSocket();
    loadChats();
    loadContacts();
    searchInput.addEventListener('input', debounce(async () => {
        const q = searchInput.value.trim();
        if (q.length < 2) return;
        const results = await apiCall(`search?user_id=${currentUserId}&q=${encodeURIComponent(q)}`, 'GET');
        displaySearchResults(results);
    }, 500));
    const logoutBtn = document.createElement('button');
    logoutBtn.textContent = 'Выйти';
    logoutBtn.style.marginLeft = '10px';
    logoutBtn.onclick = () => {
        if (ws) ws.close();
        currentUserId = null;
        appDiv.classList.add('hidden');
        authDiv.classList.remove('hidden');
    };
    document.querySelector('.user-info').appendChild(logoutBtn);
}

function connectWebSocket() {
    ws = new WebSocket(`ws://localhost:8080/ws?uid=${currentUserId}`);
    ws.onopen = () => console.log('WS connected');
    ws.onmessage = (e) => {
        const data = JSON.parse(e.data);
        if (data.type === 'new_message') {
            const msg = data.message;
            if (currentChat && currentChat.id === msg.chat_id) {
                appendMessage(msg);
                markMessageRead(msg.id);
            } else {
                unreadCounts[msg.chat_id] = (unreadCounts[msg.chat_id] || 0) + 1;
                loadChats();
            }
        } else if (data.type === 'typing') {
            if (currentChat && currentChat.id === data.chat_id && data.user_id !== currentUserId) {
                typingIndicator.innerText = data.is_typing ? 'Печатает...' : '';
            }
        } else if (data.type === 'status') {
            updateMessageStatus(data.msg_id, data.status);
        }
    };
    ws.onclose = () => setTimeout(connectWebSocket, 3000);
}

function sendTyping(isTyping) {
    if (!currentChat || !ws || ws.readyState !== WebSocket.OPEN) return;
    ws.send(JSON.stringify({ type: 'typing', chat_id: currentChat.id, is_typing: isTyping }));
}
messageInput.addEventListener('focus', () => sendTyping(true));
messageInput.addEventListener('blur', () => sendTyping(false));
messageInput.addEventListener('input', () => {
    if (typingTimeout) clearTimeout(typingTimeout);
    sendTyping(true);
    typingTimeout = setTimeout(() => sendTyping(false), 1000);
});

async function loadChats() {
    const chats = await apiCall(`chats?user_id=${currentUserId}`, 'GET');
    chatsListDiv.innerHTML = '';
    for (let chat of chats) {
        const div = document.createElement('div');
        div.className = 'chat-item' + (currentChat?.id === chat.id ? ' active-chat' : '');
        let displayName = chat.is_group ? chat.name : await getChatPartnerName(chat.id);
        const unread = unreadCounts[chat.id] || 0;
        const badge = unread > 0 ? `<span class="unread-badge">${unread}</span>` : '';
        div.innerHTML = `${displayName} ${badge}`;
        div.onclick = () => openChat(chat.id, displayName, chat.is_group);
        chatsListDiv.appendChild(div);
    }
}

async function getChatPartnerName(chatId) {
    const participants = await apiCall(`chat_participants?chat_id=${chatId}`, 'GET');
    const otherId = participants.find(id => id !== currentUserId);
    if (!otherId) return 'Unknown';
    const user = await apiCall(`profile?user_id=${otherId}`, 'GET');
    return user.name;
}

async function loadContacts() {
    const contacts = await apiCall(`contacts?user_id=${currentUserId}`, 'GET');
    contactsListDiv.innerHTML = '';
    for (let c of contacts) {
        const div = document.createElement('div');
        div.className = 'contact-item';
        div.innerHTML = `${c.name} (${c.login}) 
            <button class="del-contact" data-id="${c.id}" style="float:right; background:red; color:white; border:none; border-radius:3px;">✖</button>`;
        div.querySelector('.del-contact').onclick = async (e) => {
            e.stopPropagation();
            if (confirm(`Удалить контакт ${c.name}?`)) {
                await apiCall(`contacts?user_id=${currentUserId}`, 'DELETE', { contact_id: c.id });
                loadContacts();
            }
        };
        div.onclick = () => createOrOpenPrivateChat(c.id);
        contactsListDiv.appendChild(div);
    }
}

async function findPrivateChat(userId1, userId2) {
    const chats = await apiCall(`chats?user_id=${userId1}`, 'GET');
    for (let chat of chats) {
        if (!chat.is_group) {
            const participants = await apiCall(`chat_participants?chat_id=${chat.id}`, 'GET');
            if (participants.includes(userId1) && participants.includes(userId2)) {
                return chat;
            }
        }
    }
    return null;
}

async function createOrOpenPrivateChat(contactUserId) {
    const existing = await findPrivateChat(currentUserId, contactUserId);
    if (existing) {
        const partnerName = await getChatPartnerName(existing.id);
        openChat(existing.id, partnerName, false);
    } else {
        const res = await apiCall('chats', 'POST', { 
            name: "", 
            user_ids: [currentUserId, contactUserId],
            creator_id: currentUserId
        });
        const partnerName = await getChatPartnerName(res.chat_id);
        openChat(res.chat_id, partnerName, false);
        loadChats();
    }
}

async function openChat(chatId, displayName, isGroup) {
    currentChat = { id: chatId, name: displayName, isGroup };
    chatNameSpan.innerText = displayName;
    const messages = await apiCall(`messages?chat_id=${chatId}`, 'GET');
    messagesDiv.innerHTML = '';
    messages.forEach(msg => appendMessage(msg));
    messagesDiv.scrollTop = messagesDiv.scrollHeight;
    if (unreadCounts[chatId]) delete unreadCounts[chatId];
    markChatAsRead(chatId);
    loadChats();
    deleteChatBtn.style.display = 'inline-block';
    if (isGroup) {
        const info = await apiCall(`group/info?chat_id=${chatId}`, 'GET');
        currentChat.adminId = info.admin_id;
        groupSettingsBtn.style.display = 'inline-block';
    } else {
        groupSettingsBtn.style.display = 'none';
    }
}

function appendMessage(msg) {
    const div = document.createElement('div');
    div.className = `message ${msg.from_user_id === currentUserId ? 'message-mine' : 'message-other'}`;
    const bubble = document.createElement('div');
    bubble.className = 'message-bubble';
    let statusSpan = '';
    if (msg.from_user_id === currentUserId) {
        statusSpan = `<span class="message-status">${msg.status}</span>`;
    }
    bubble.innerHTML = `<strong>${msg.from_name}</strong><br>${escapeHtml(msg.text)}${statusSpan}`;
    div.appendChild(bubble);
    messagesDiv.appendChild(div);
    messagesDiv.scrollTop = messagesDiv.scrollHeight;
}

async function markChatAsRead(chatId) {
    const messages = await apiCall(`messages?chat_id=${chatId}`, 'GET');
    const unreadMessages = messages.filter(m => m.from_user_id !== currentUserId && m.status !== 'read');
    for (let msg of unreadMessages) {
        if (ws && ws.readyState === WebSocket.OPEN) {
            ws.send(JSON.stringify({ type: 'message_read', msg_id: msg.id }));
        }
    }
}

function markMessageRead(msgId) {
    if (ws && ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({ type: 'message_read', msg_id: msgId }));
    }
}

document.getElementById('sendBtn').onclick = () => {
    if (!currentChat) { alert('Выберите чат'); return; }
    const text = messageInput.value.trim();
    if (!text) return;
    if (!ws || ws.readyState !== WebSocket.OPEN) { alert('Нет соединения'); return; }
    ws.send(JSON.stringify({ type: 'new_message', chat_id: currentChat.id, text }));
    messageInput.value = '';
};

document.getElementById('addContactBtn').onclick = async () => {
    const login = prompt('Введите логин контакта:');
    if (!login) return;
    try {
        await apiCall(`contacts?user_id=${currentUserId}`, 'POST', { contact_login: login });
        loadContacts();
    } catch(e) { alert('Пользователь не найден'); }
};

deleteChatBtn.onclick = async () => {
    if (!currentChat) return;
    if (confirm('Удалить чат и всю историю?')) {
        await apiCall(`chat/delete?chat_id=${currentChat.id}&user_id=${currentUserId}`, 'DELETE');
        currentChat = null;
        loadChats();
        messagesDiv.innerHTML = '';
        chatNameSpan.innerText = 'Выберите чат';
        deleteChatBtn.style.display = 'none';
        groupSettingsBtn.style.display = 'none';
    }
};

groupSettingsBtn.onclick = async () => {
    if (!currentChat || !currentChat.isGroup) return;
    const info = await apiCall(`group/info?chat_id=${currentChat.id}`, 'GET');
    const isAdmin = (info.admin_id === currentUserId);
    let membersList = '';
    for (let uid of info.members) {
        const user = await apiCall(`profile?user_id=${uid}`, 'GET');
        membersList += `${user.name} (${user.login})`;
        if (isAdmin && uid !== currentUserId) {
            membersList += ` [удалить]`;
        }
        membersList += '\n';
    }
    const action = prompt(`Группа: ${info.group_name}\nАдмин: ${isAdmin ? 'Вы' : 'Другой пользователь'}\nУчастники:\n${membersList}\n\nВведите:\n"add" - добавить участника (только админ)\n"remove" - удалить участника (только админ)\n"leave" - выйти из группы`);
    if (action === 'add' && isAdmin) {
        const login = prompt('Логин пользователя для добавления:');
        if (login) {
            try {
                const user = await apiCall(`user_by_login?login=${login}`, 'GET');
                await apiCall('group/add_member', 'POST', { chat_id: currentChat.id, user_id: user.id, requester_id: currentUserId });
                alert('Участник добавлен');
                groupSettingsBtn.click(); // обновить
            } catch(e) { alert('Пользователь не найден'); }
        }
    } else if (action === 'remove' && isAdmin) {
        const login = prompt('Логин пользователя для удаления:');
        if (login) {
            try {
                const user = await apiCall(`user_by_login?login=${login}`, 'GET');
                await apiCall('group/remove_member', 'DELETE', { chat_id: currentChat.id, user_id: user.id, requester_id: currentUserId });
                alert('Участник удалён');
                groupSettingsBtn.click();
            } catch(e) { alert('Пользователь не найден'); }
        }
    } else if (action === 'leave') {
        await apiCall('group/remove_member', 'DELETE', { chat_id: currentChat.id, user_id: currentUserId, requester_id: currentUserId });
        alert('Вы вышли из группы');
        currentChat = null;
        loadChats();
        messagesDiv.innerHTML = '';
        chatNameSpan.innerText = 'Выберите чат';
        deleteChatBtn.style.display = 'none';
        groupSettingsBtn.style.display = 'none';
    }
};

document.getElementById('profileBtn').onclick = () => {
    document.getElementById('profileModal').classList.remove('hidden');
    document.getElementById('profileName').value = currentUserName;
};
document.querySelector('.close').onclick = () => {
    document.getElementById('profileModal').classList.add('hidden');
};
document.getElementById('saveProfile').onclick = async () => {
    const newName = document.getElementById('profileName').value;
    const newPass = document.getElementById('profilePassword').value;
    await apiCall(`profile?user_id=${currentUserId}`, 'PUT', { name: newName, password: newPass });
    currentUserName = newName;
    userNameSpan.innerText = newName;
    document.getElementById('profileModal').classList.add('hidden');
    loadChats();
};

function escapeHtml(str) {
    return str.replace(/[&<>]/g, function(m) {
        if (m === '&') return '&amp;';
        if (m === '<') return '&lt;';
        if (m === '>') return '&gt;';
        return m;
    });
}
function debounce(fn, delay) {
    let timer;
    return function(...args) {
        clearTimeout(timer);
        timer = setTimeout(() => fn.apply(this, args), delay);
    };
}
async function displaySearchResults(results) {
    if (!results.length) return;
    messagesDiv.innerHTML = '<h3>Результаты поиска:</h3>';
    for (let msg of results) appendMessage(msg);
}
function updateMessageStatus(msgId, status) {
    if (currentChat) {
        apiCall(`messages?chat_id=${currentChat.id}`, 'GET').then(messages => {
            messagesDiv.innerHTML = '';
            messages.forEach(msg => appendMessage(msg));
        });
    }
}

createGroupBtn.onclick = async () => {
    const groupName = prompt('Название группы:');
    if (!groupName) return;
    const logins = prompt('Участники (логины через запятую, включая вас):');
    if (!logins) return;
    const loginList = logins.split(',').map(s => s.trim());
    const userIds = [];
    for (let login of loginList) {
        try {
            const user = await apiCall(`user_by_login?login=${login}`, 'GET');
            userIds.push(user.id);
        } catch(e) { alert(`Пользователь ${login} не найден`); return; }
    }
    const res = await apiCall('chats', 'POST', { 
        name: groupName, 
        user_ids: userIds,
        creator_id: currentUserId
    });
    loadChats();
    openChat(res.chat_id, groupName, true);
};