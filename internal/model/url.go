package model

import "time"

type URL struct {
	ShortCode string    `json:"short_code"`
	LongURL   string    `json:"long_url"`
	Clicks    int64     `json:"clicks"`
	CreatedAt time.Time `json:"created_at"`
}

type ShortenRequest struct {
	LongURL string `json:"long_url"`
}

type ShortenResponse struct {
	ShortCode string `json:"short_code"`
	ShortURL  string `json:"short_url"`
}

type URLStatsResponse struct {
	ShortCode string `json:"short_code"`
	LongURL   string `json:"long_url"`
	Clicks    int64  `json:"clicks"`
}
