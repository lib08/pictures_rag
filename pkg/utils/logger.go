package utils

import (
	"os"
	"path/filepath"
	"time"

	"github.com/sirupsen/logrus"
)

var Logger *logrus.Logger

// InitLogger initializes the logger with proper configuration
func InitLogger(logLevel string, logPath string) error {
	Logger = logrus.New()

	// Set log level
	level, err := logrus.ParseLevel(logLevel)
	if err != nil {
		level = logrus.InfoLevel
	}
	Logger.SetLevel(level)

	// Set formatter
	Logger.SetFormatter(&logrus.JSONFormatter{
		TimestampFormat: time.RFC3339,
	})

	// Create log directory if it doesn't exist
	if logPath != "" {
		logDir := filepath.Dir(logPath)
		if err := os.MkdirAll(logDir, 0755); err != nil {
			return err
		}

		// Create log file
		logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			return err
		}

		Logger.SetOutput(logFile)
	} else {
		Logger.SetOutput(os.Stdout)
	}

	return nil
}

// GetLogger returns the configured logger instance
func GetLogger() *logrus.Logger {
	if Logger == nil {
		// Initialize with default settings if not already initialized
		InitLogger("info", "")
	}
	return Logger
}

// LogError logs error with context
func LogError(err error, message string, fields map[string]interface{}) {
	logger := GetLogger()
	entry := logger.WithError(err)
	if fields != nil {
		entry = entry.WithFields(fields)
	}
	entry.Error(message)
}

// LogInfo logs info message with context
func LogInfo(message string, fields map[string]interface{}) {
	logger := GetLogger()
	if fields != nil {
		logger.WithFields(fields).Info(message)
	} else {
		logger.Info(message)
	}
}

// LogWarn logs warning message with context
func LogWarn(message string, fields map[string]interface{}) {
	logger := GetLogger()
	if fields != nil {
		logger.WithFields(fields).Warn(message)
	} else {
		logger.Warn(message)
	}
}

// LogDebug logs debug message with context
func LogDebug(message string, fields map[string]interface{}) {
	logger := GetLogger()
	if fields != nil {
		logger.WithFields(fields).Debug(message)
	} else {
		logger.Debug(message)
	}
}
