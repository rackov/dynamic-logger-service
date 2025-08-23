package main

import (
	"context"
	"dynamic-logger-service/internal/app"
	"dynamic-logger-service/internal/logger"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	// Создаем директорию для логов, если она не существует
	if err := os.MkdirAll("logs", 0755); err != nil {
		// Используем стандартный log, так как наш логгер еще не инициализирован
		logger.GetLogger().Fatalf("Не удалось создать директорию для логов: %v", err)
	}

	// Инициализируем логгер
	appLogger := logger.GetLogger()
	appLogger.Info("Запуск сервиса с динамическим логированием на Gin...")

	// Создаем gin-движок
	// gin.Default() использует middleware для логирования и восстановления после паник
	r := gin.Default()

	// Настраиваем маршруты
	app.SetupRoutes(r)

	// Создаем HTTP-сервер
	srv := &http.Server{
		Addr:    ":8080",
		Handler: r,
	}

	// Запускаем сервер в горутине
	go func() {
		appLogger.Info("Сервер слушает на порту :8080")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			appLogger.Fatalf("Сервер завершился с ошибкой: %v", err)
		}
	}()

	// Обработка плавного завершения работы
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	appLogger.Info("Завершение работы сервера...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		appLogger.Fatalf("Сервер был принудительно остановлен: %v", err)
	}

	appLogger.Info("Сервер остановлен")
}
