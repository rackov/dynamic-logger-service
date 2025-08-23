package app

import (
	"bufio"
	"dynamic-logger-service/internal/logger"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

// SetupRoutes настраивает все маршруты для gin-движка.
func SetupRoutes(r *gin.Engine) {
	// Группа роутов для управления логированием
	logGroup := r.Group("/log")
	{
		logGroup.POST("/level", setLogLevelHandler)
		logGroup.GET("/test", testLogHandler)
	}

	// Роут для просмотра логов
	r.GET("/logs", getLogsHandler)
}

// setLogLevelHandler обрабатывает POST-запросы для изменения уровня логирования.
// Ожидает JSON-тело вида: {"level": "debug"}
func setLogLevelHandler(c *gin.Context) {
	type LogLevelRequest struct {
		Level string `json:"level" binding:"required"`
	}

	var req LogLevelRequest
	// gin.ShouldBindJSON пытается распарсить тело запроса в структуру
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный формат JSON или отсутствует поле 'level'"})
		return
	}

	if err := logger.SetLevel(req.Level); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный уровень логирования"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "success", "message": "Уровень логирования установлен на " + req.Level})
}

// testLogHandler - простой эндпоинт для генерации логов разных уровней.
func testLogHandler(c *gin.Context) {
	log := logger.GetLogger()

	// --- Добавляем кастомные поля ---
	// Создаем запись лога с дополнительными полями
	contextLogger := log.WithFields(logrus.Fields{
		"request_id": c.GetHeader("X-Request-ID"), // Пример: ID запроса из заголовка
		"service":    "dynamic-logger-service",    // Имя нашего сервиса
		"handler":    "testLogHandler",            // Имя обработчика
		"version":    "1.2.3",                     // Версия приложения
	})

	contextLogger.Info("Это INFO сообщение с кастомными полями ")
	log.Debug("Это DEBUG сообщение.")
	log.Info("Это INFO сообщение.")
	log.Warn("Это WARNING сообщение.")
	log.Error("Это ERROR сообщение.")
	log.Trace("Это TRACE сообщение.")

	c.JSON(http.StatusOK, gin.H{"status": "логи сгенерированы"})
}

// getLogsHandler отображает последние N строк лог-файла.
func getLogsHandler(c *gin.Context) {
	logFilePath := logger.GetLogFilePath()

	file, err := os.Open(logFilePath)
	if err != nil {
		c.String(http.StatusInternalServerError, "Не удалось открыть лог-файл: %v", err)
		return
	}
	defer file.Close()

	// --- 1. ПАРСИНГ ПАРАМЕТРОВ ЗАПРОСА ---

	// Параметр для ограничения количества строк (остается как было)
	linesStr := c.DefaultQuery("lines", "50")
	lines, err := strconv.Atoi(linesStr)
	if err != nil || lines <= 0 {
		c.String(http.StatusBadRequest, "Неверный параметр 'lines'")
		return
	}

	// НОВЫЕ ПАРАМЕТРЫ: Время начала и конца
	startTimeStr := c.Query("start_time")
	endTimeStr := c.Query("end_time")

	var startTime, endTime *time.Time
	var layout = "2006-01-02 15:04:05.000" // Важно! Формат должен совпадать с форматом в логах

	if startTimeStr != "" {
		st, err := time.Parse(layout, startTimeStr)
		if err != nil {
			c.String(http.StatusBadRequest, "Неверный формат start_time. Ожидается: %s", layout)
			return
		}
		startTime = &st
	}

	if endTimeStr != "" {
		et, err := time.Parse(layout, endTimeStr)
		if err != nil {
			c.String(http.StatusBadRequest, "Неверный формат end_time. Ожидается: %s", layout)
			return
		}
		endTime = &et
	}

	// --- 2. ЧТЕНИЕ И ФИЛЬТРАЦИЯ ЛОГОВ ---

	var filteredLogs []string
	scanner := bufio.NewScanner(file)

	// Вспомогательная структура для парсинга JSON из лога
	type LogEntry struct {
		Time string `json:"time"`
		// Другие поля нам не важны для фильтрации
	}

	for scanner.Scan() {
		line := scanner.Text()

		// Если фильтрация по времени не установлена, просто добавляем строку
		if startTime == nil && endTime == nil {
			filteredLogs = append(filteredLogs, line)
			continue
		}

		// Парсим JSON, чтобы получить время
		var entry LogEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			// Если строка не валидный JSON, пропускаем ее или можно добавить в результат
			continue
		}

		// Парсим время из поля Time
		logTime, err := time.Parse(layout, entry.Time)
		if err != nil {
			// Если время не удалось распарсить, пропускаем строку
			continue
		}

		// --- 3. ПРИМЕНЕНИЕ ФИЛЬТРА ---
		passesFilter := true

		if startTime != nil && logTime.Before(*startTime) {
			passesFilter = false
		}

		if endTime != nil && logTime.After(*endTime) {
			passesFilter = false
		}

		if passesFilter {
			filteredLogs = append(filteredLogs, line)
		}
	}

	if err := scanner.Err(); err != nil {
		c.String(http.StatusInternalServerError, "Ошибка чтения лог-файла: %v", err)
		return
	}

	// --- 4. ФОРМИРОВАНИЕ ОТВЕТА ---

	// Определяем, с какой строки начинать вывод (учитываем параметр lines)
	startIndex := len(filteredLogs) - lines
	if startIndex < 0 {
		startIndex = 0
	}

	result := strings.Join(filteredLogs[startIndex:], "\n")

	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.String(http.StatusOK, result)
}
