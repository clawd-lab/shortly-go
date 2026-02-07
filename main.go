package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/teris-io/shortid"
)

var db *sql.DB

type ShortenRequest struct {
	URL string `json:"url" binding:"required,url"`
}

func initDB() {
	var err error
	// Use PGBOUNCER_URL or fallback to direct PG URL
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		// Default for local development pointing to PgBouncer
		connStr = "postgres://postgres:postgres@localhost:6432/shortly?sslmode=disable"
	}

	db, err = sql.Open("postgres", connStr)
	if err != nil {
		log.Fatalf("Error opening database: %v", err)
	}

	// Connection pooling settings optimized for PgBouncer
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(5 * time.Minute)

	// Verify connection
	err = db.Ping()
	if err != nil {
		log.Fatalf("Could not connect to Database: %v", err)
	}

	// Initialize schema
	createTableQuery := `
	CREATE TABLE IF NOT EXISTS urls (
		code TEXT PRIMARY KEY,
		original_url TEXT NOT NULL,
		created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
	);
	CREATE INDEX IF NOT EXISTS idx_urls_code ON urls(code);
	`
	_, err = db.Exec(createTableQuery)
	if err != nil {
		log.Fatalf("Failed to initialize schema: %v", err)
	}
}

func main() {
	initDB()
	defer db.Close()

	r := gin.Default()

	// Middleware to log latency
	r.Use(func(c *gin.Context) {
		start := time.Now()
		c.Next()
		latency := time.Since(start)
		log.Printf("Latency: %v", latency)
	})

	// POST /shorten
	r.POST("/shorten", func(c *gin.Context) {
		var req ShortenRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid URL"})
			return
		}

		code, err := shortid.Generate()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Generation failed"})
			return
		}

		_, err = db.Exec("INSERT INTO urls (code, original_url) VALUES ($1, $2)", code, req.URL)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database save failed"})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"short_code": code,
			"short_url":  fmt.Sprintf("http://%s/%s", c.Request.Host, code),
		})
	})

	// GET /:code
	r.GET("/:code", func(c *gin.Context) {
		code := c.Param("code")
		var originalURL string

		err := db.QueryRow("SELECT original_url FROM urls WHERE code = $1", code).Scan(&originalURL)
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "URL not found"})
			return
		} else if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
			return
		}

		c.Redirect(http.StatusMovedPermanently, originalURL)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	r.Run(":" + port)
}
