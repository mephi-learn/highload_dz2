# Используем multi-stage build для создания минимального образа

# Этап сборки
FROM golang:1.25-alpine AS builder

WORKDIR /app

# Копируем go.mod и go.sum и загружаем зависимости
COPY go.mod ./
COPY go.sum ./
RUN go mod tidy

# Копируем исходный код приложения
COPY . .

# Собираем приложение
# CGO_ENABLED=0 для статической линковки
# -a для пересборки всех пакетов
# -installsuffix nocgo для избежания проблем с библиотеками cgo
# -ldflags "-s -w" для уменьшения размера бинарника (удаляет отладочную информацию)
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix nocgo -ldflags="-s -w" -o /app/go-microservice .

# Этап финального образа
FROM scratch AS final

# Копируем CA-сертификаты из образа сборки, чтобы наше приложение могло выполнять HTTPS-запросы
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

WORKDIR /root/

# Копируем собранный бинарник из этапа сборки
COPY --from=builder /app/go-microservice .

# Копируем .env.example (или .env, если он будет нужен в образе)
# Обычно .env не копируется в продакшн образ, а переменные передаются при запуске
# Но для удобства разработки и тестирования можем добавить .env.example
COPY .env.example .

# Открываем порт, который использует приложение
EXPOSE 8080

# Команда для запуска приложения
CMD ["./go-microservice"]
