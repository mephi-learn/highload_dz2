#!/bin/bash

# Скрипт для нагрузочного тестирования с использованием wrk

# Проверяем наличие wrk
if ! command -v wrk &> /dev/null
then
    echo "wrk не найден. Пожалуйста, установите его."
    echo "Например, для Debian/Ubuntu: sudo apt install wrk"
    echo "Для macOS: brew install wrk"
    exit 1
fi

echo "Запуск нагрузочного тестирования GET /api/users"
echo "Ожидаем > 1000 RPS, < 10 мс latency, 0 ошибок."

# -t12: 12 тредов
# -c500: 500 одновременных соединений
# -d60s: длительность 60 секунд
# --latency: вывод статистики задержек
wrk -t12 -c500 -d60s --latency http://localhost:8080/api/users

echo ""
echo "Запуск нагрузочного тестирования POST /api/users (создание пользователя)"
echo "Примечание: POST запросы могут быть медленнее из-за создания новых данных."
echo "В этом тесте каждый запрос создает нового пользователя, что может повлиять на RPS."

# Скрипт Lua для POST запроса
cat <<EOF > post.lua
wrk.method = "POST"
wrk.headers["Content-Type"] = "application/json"
wrk.body   = '{"name":"Test User", "email":"test@example.com"}'
wrk.path = "/api/users"
EOF

wrk -t12 -c500 -d60s -s post.lua http://localhost:8080

rm post.lua # Удаляем временный файл

echo ""
echo "Чтобы просмотреть метрики Prometheus, выполните: curl http://localhost:8080/metrics"
