package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/teris-io/shortid"
)

var (
	ctx         = context.Background()
	redisClient *redis.Client
)

type ShortenRequest struct {
	URL string `json:"url" binding:"required,url"`
}

func initRedis() {
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}

	redisClient = redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: "", // no password set
		DB:       0,  // use default DB
	})

	// Check connection
	_, err := redisClient.Ping(ctx).Result()
	if err != nil {
		log.Fatalf("Could not connect to Redis: %v", err)
	}
}

func main() {
	initRedis()

	r := gin.Default()

	// Middleware to log latency
	r.Use(func(c *gin.Context) {
		start := time.Now()
		c.Next()
		latency := time.Since(start)
		log.Printf("Latency: %v", latency)
	})

	// POST /shorten: Accepts long URL, returns short code
	r.POST("/shorten", func(c *gin.Context) {
		var req ShortenRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid URL"})
			return
		}

		// Generate a unique short code
		code, err := shortid.Generate()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate short code"})
			return
		}

		// Save mapping in Redis (Key: code, Value: URL)
		err = redisClient.Set(ctx, code, req.URL, 0).Err()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save to database"})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"short_code": code,
			"short_url":  c.Request.Host + "/" + code,
		})
	})

	// GET /:code: Redirects to the long URL
	r.GET("/:code", func(c *gin.Context) {
		code := c.Param("code")

		// Retrieve the original URL from Redis
		url, err := redisClient.Get(ctx, code).Result()
		if err == redis.Nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "URL not found"})
			return
		} else if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
			return
		}

		c.Redirect(http.StatusMovedPermanently, url)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	r.Run(":" + port)
}
