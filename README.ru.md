# WS_Server

[English](README.md) · [Русский](README.ru.md) · [Security](SECURITY.md) · [Artur Saleev](https://webeasy.kz)

Бесплатный WebSocket-сервер с открытым кодом на Go. Показывайте пользователю ход фоновой задачи, уведомляйте команду или обновляйте панель мониторинга из любого приложения, которое может отправить JSON по HTTP. Достаточно одного исполняемого файла и одного файла настроек. База данных и брокер не нужны.

> **Только для доверенной сети.** Не открывайте сервер напрямую в интернет. Используйте защищённый обратный прокси или API-шлюз. Встроенной аутентификации и авторизации нет. Любой клиент может указать чужой UUID, заменить сеанс или войти в комнату. HTTPS шифрует трафик, но не заменяет авторизацию.

## Быстрый старт

Скачайте архив для своей ОС и процессора и SHA256SUMS со [страницы релизов](https://github.com/ArturSaleev/WS_Server/releases). Сверьте сумму перед распаковкой. Пример для Linux AMD64 и v1.0.0. Для macOS замените linux на darwin, для ARM используйте arm64.

```sh
shasum -a 256 WS_Server_v1.0.0_linux_amd64.tar.gz
tar -xzf WS_Server_v1.0.0_linux_amd64.tar.gz
./WS_Server
```

На Windows проверьте ZIP командой Get-FileHash -Algorithm SHA256, распакуйте и запустите .\WS_Server.exe. Рабочая папка должна содержать config.json. Сервер слушает все интерфейсы, поэтому заранее ограничьте доступ.

### Сборка из исходников с актуальной стабильной версией Go

```sh
git clone https://github.com/ArturSaleev/WS_Server.git
cd WS_Server
go test ./...
go build -o WS_Server .
./WS_Server
```

## WebSocket API · JavaScript

Откройте консоль браузера на локальной HTTP-странице. Дождитесь «connected» и выполните пример cURL в другом терминале.

```js
const id = "b6d3f7c4-6e89-4b0c-9e5a-27a8c2e5b7c3";
const room = "217d8828-4af4-4d19-b16c-13038c183f65";
const ws = new WebSocket("ws://127.0.0.1:8080/ws?user_id=" + id + "&room_id=" + room);
ws.onopen = () => console.log("connected");
ws.onmessage = e => console.log(JSON.parse(e.data));
```

GET /ws открывает соединение. Обязателен user_id, параметр room_id необязателен. Везде пишите UUID одинаково. Неверный UUID даёт 400, запрещённый Origin даёт 403. Последнее зарегистрированное соединение заменяет предыдущее. На одно соединение доступна одна комната.

## REST API · cURL

```sh
curl http://127.0.0.1:8080/ping
curl http://127.0.0.1:8080/send -H 'Content-Type: application/json' \
  -d '{"type":"job.done","message":"Ready","user_ids":["b6d3f7c4-6e89-4b0c-9e5a-27a8c2e5b7c3"]}'
```

GET /ping возвращает 200 ok. POST /send принимает один объект JSON. **200 sent не гарантирует доставку** и возможен даже при отсутствии адресатов в сети. Ошибки включают 400 для неверного JSON или адресата, 405 для других методов и 413 при превышении 10 КиБ с учётом пробелов.

### Формат сообщения

Оба транспорта используют один формат. type задаёт произвольное строковое имя события, message содержит текст. По умолчанию обе строки пустые. Неизвестные поля отбрасываются. Нужен непустой массив строк UUID в user_ids либо UUID комнаты в room. **Приоритет у room**, при этом проверяются все адресаты. Получатели видят весь объект, включая список адресатов.

```json
{"type":"notice","message":"Hello team","user_ids":["b6d3f7c4-6e89-4b0c-9e5a-27a8c2e5b7c3","b5931431-2598-403c-9fad-bf61b414bc1f"]}
```

### Отправка через WebSocket и список пользователей

Установите ws_allow_client_messages в true, перезапустите сервер и заново подключите клиент JavaScript выше. После открытия соединения выполните команды. Только разрешённые отправители могут запросить online_list. Эта команда WebSocket игнорирует адресатов и возвращает запросившему список всех подключённых UUID в произвольном порядке. По HTTP это обычный тип события.

```js
ws.send(JSON.stringify({type: "notice", message: "Hello room", room}));
ws.send(JSON.stringify({type: "online_list"}));
```

```json
{"type":"online_list","users":["b6d3f7c4-6e89-4b0c-9e5a-27a8c2e5b7c3"]}
```

Сервер игнорирует ошибочные и запрещённые сообщения WS. Входящее сообщение больше 10 КиБ закрывает соединение (1009). Сервер отправляет Ping каждые 54 секунды и ждёт Pong в течение 60 секунд с подключения или предыдущего Pong. Клиент должен продолжать читать кадры.

## config.json

После изменений перезапустите сервер. См. [пример](config.json).

| Параметр | Назначение |
|---|---|
| server_mode | http для HTTP/WS либо https для HTTPS/WSS |
| port | Порт TCP строкой, в примере "8080" |
| cert_file_path | Цепочка сертификатов HTTPS в PEM |
| key_file_path | Закрытый ключ HTTPS в PEM |
| allowed_origins | Точные значения Origin для WS, например ["https://app.example.org"]. Пустой или отсутствующий список разрешает все. Без Origin проверка пропускается. |
| ws_allow_client_messages | false запрещает публикацию и запрос списка по WS. HTTP остаётся доступен. |
| ws_allowed_senders | Список UUID при включённой отправке. Пустой разрешает всем. |

Для TLS выберите https, укажите пути к обоим файлам и используйте https:// и wss:// с именем хоста из сертификата. Если TLS завершается на прокси, ограничьте HTTP-доступ к серверу межсетевым экраном.

## Примеры для серверных приложений

### PHP 8 · ext-curl

```php
<?php
$c = curl_init('http://127.0.0.1:8080/send');
curl_setopt_array($c, [
    CURLOPT_HTTPHEADER => ['Content-Type: application/json'],
    CURLOPT_POSTFIELDS => json_encode(['type'=>'notice', 'message'=>'Hello',
        'user_ids'=>['b6d3f7c4-6e89-4b0c-9e5a-27a8c2e5b7c3']], JSON_THROW_ON_ERROR),
    CURLOPT_TIMEOUT => 5, CURLOPT_FAILONERROR => true,
]);
if (curl_exec($c) === false) throw new RuntimeException(curl_error($c));
```

### Laravel

```php
use Illuminate\Support\Facades\Http;

Http::timeout(5)->post('http://127.0.0.1:8080/send', [
    'type' => 'notice', 'message' => 'Hello',
    'room' => '217d8828-4af4-4d19-b16c-13038c183f65',
])->throw();
```

### Python 3

```python
import json
from urllib.request import Request, urlopen

event = {"type": "notice", "message": "Hello",
         "user_ids": ["b6d3f7c4-6e89-4b0c-9e5a-27a8c2e5b7c3"]}
req = Request("http://127.0.0.1:8080/send", json.dumps(event).encode(),
              {"Content-Type": "application/json"})
with urlopen(req, timeout=5) as response:
    print(response.read().decode())
```

### Go

```go
package main

import (
    "log"
    "net/http"
    "strings"
    "time"
)

func main() {
    client := http.Client{Timeout: 5 * time.Second}
    body := strings.NewReader(`{"type":"notice","message":"Hello","room":"217d8828-4af4-4d19-b16c-13038c183f65"}`)
    resp, err := client.Post("http://127.0.0.1:8080/send", "application/json", body)
    if err != nil { log.Fatal(err) }
    defer resp.Body.Close()
    log.Print(resp.Status)
}
```

## Архитектура и ограничения

Один процесс маршрутизирует события через таблицы пользователей и комнат в памяти. На соединение работают две горутины для чтения и записи. При переполнении очереди из 256 сообщений сервер отключает медленного клиента. Сообщения для отключённых пользователей теряются. Истории, повторных попыток, обмена между экземплярами и внешних сервисов нет.

[MIT License](LICENSE) © 2025 Artur Saleev · [Third-party notices](THIRD_PARTY_NOTICES)
