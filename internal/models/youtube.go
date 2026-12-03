package models

// YoutubeDetails is what the app needs to show an event's video or channel again, and to learn
// the user's taste from it.
type YoutubeDetails struct {
	Title           string   `json:"title,omitempty"`
	Channel         string   `json:"channel,omitempty"`
	ChannelAvatar   string   `json:"channel_avatar,omitempty"`
	Description     string   `json:"description,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	DurationSeconds int      `json:"duration_seconds,omitempty"`
	IsLive          bool     `json:"is_live,omitempty"`
}

// YoutubeEvent is one thing the user did in YouTube mode. ClientID is the app's own id for it,
// so a retried upload stores it once. HappenedAt is ms since the epoch.
type YoutubeEvent struct {
	ID              int64          `json:"id"`
	ClientID        string         `json:"client_id"`
	Kind            string         `json:"kind"`
	VideoID         string         `json:"video_id,omitempty"`
	ChannelID       string         `json:"channel_id,omitempty"`
	Topic           string         `json:"topic,omitempty"`
	Progress        float64        `json:"progress,omitempty"`
	PositionSeconds int            `json:"position_seconds,omitempty"`
	Details         YoutubeDetails `json:"details"`
	Source          string         `json:"source"`
	Device          string         `json:"device,omitempty"`
	HappenedAt      int64          `json:"happened_at"`
}

type YoutubeEventsRequest struct {
	Events []YoutubeEvent `json:"events"`
}

type YoutubeEventsResponse struct {
	Items []YoutubeEvent `json:"items"`
}
