package beli

import (
	"encoding/json"
	"strings"
)

type TokenPair struct {
	Access  string `json:"access"`
	Refresh string `json:"refresh"`
}

type User struct {
	ID           string  `json:"id"`
	Username     string  `json:"username"`
	FirstName    string  `json:"first_name"`
	LastName     string  `json:"last_name"`
	FullName     string  `json:"full_name"`
	HomeCity     *string `json:"home_city"`
	Bio          *string `json:"bio"`
	ProfilePhoto *string `json:"profile_photo"`
	Public       bool    `json:"public"`
	CreatedAt    string  `json:"created_dt"`
}

type Label string

func (l *Label) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*l = Label(strings.TrimSpace(s))
		return nil
	}
	var obj struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &obj); err == nil {
		*l = Label(strings.TrimSpace(obj.Name))
		return nil
	}
	return nil
}

type Score struct {
	UserID     string  `json:"user_id"`
	BusinessID int     `json:"business_id"`
	Value      float64 `json:"value"`
	Category   string  `json:"category"`
	Labels     []Label `json:"labels"`
}

type Business struct {
	ID               int      `json:"id"`
	PlaceID          string   `json:"place_id"`
	Name             string   `json:"name"`
	Status           string   `json:"status"`
	City             string   `json:"city"`
	Borough          *string  `json:"borough"`
	Neighborhood     string   `json:"neighborhood"`
	Country          string   `json:"country"`
	Lat              float64  `json:"lat"`
	Lng              float64  `json:"lng"`
	Price            *int     `json:"price"`
	PriceKey         string   `json:"price_key"`
	Website          string   `json:"website"`
	PhoneNumber      string   `json:"phone_number"`
	Cuisines         []string `json:"cuisines"`
	QuickLink        string   `json:"quick_link"`
	TZ               string   `json:"tz"`
	ExternalPlaceKey string   `json:"external_place_key"`
}

type Ranking struct {
	ID              int      `json:"id"`
	User            string   `json:"user"`
	Business        Business `json:"business"`
	Value           float64  `json:"value"`
	Category        string   `json:"category"`
	CreatedAt       string   `json:"created_dt"`
	VisitDates      []string `json:"visit_dates"`
	LatestVisitDate string   `json:"latest_visit_date"`
	Score           *float64 `json:"score"`
}

type Bookmark struct {
	ID        int      `json:"id"`
	User      string   `json:"user"`
	Business  Business `json:"business"`
	Category  string   `json:"category"`
	CreatedAt string   `json:"created_dt"`
}

type FlexBool bool

func (b *FlexBool) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*b = false
		return nil
	}
	var bv bool
	if err := json.Unmarshal(data, &bv); err == nil {
		*b = FlexBool(bv)
		return nil
	}
	var sv string
	if err := json.Unmarshal(data, &sv); err == nil {
		*b = FlexBool(strings.TrimSpace(sv) != "" && !strings.EqualFold(sv, "false"))
		return nil
	}
	return nil
}

type Photo struct {
	ID           int      `json:"id"`
	Image        string   `json:"image"`
	Thumbnail    string   `json:"thumbnail"`
	BBImage      string   `json:"bb_image"`
	BBThumbnail  string   `json:"bb_thumbnail"`
	Description  string   `json:"description"`
	Order        int      `json:"order"`
	FavoriteDish FlexBool `json:"favorite_dish"`
	CreatedAt    string   `json:"created_dt"`
	Status       string   `json:"status"`
	User         string   `json:"user"`
	Business     int      `json:"business"`
}

func (p *Photo) BestImageURL() string {
	if strings.TrimSpace(p.Image) != "" {
		return strings.TrimSpace(p.Image)
	}
	return strings.TrimSpace(p.BBImage)
}

type TextNote struct {
	ID       int     `json:"id"`
	StartDT  string  `json:"start_dt"`
	EndDT    *string `json:"end_dt"`
	Value    string  `json:"value"`
	Field    int     `json:"field"`
	User     string  `json:"user"`
	Business int     `json:"business"`
	Visit    any     `json:"visit"`
}
