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
	data = trimASCIIWhitespace(data)
	if len(data) == 0 {
		return nil
	}
	switch data[0] {
	case '"':
		if content, ok := unescapedASCIIString(data); ok {
			*l = Label(string(trimASCIIWhitespace(content)))
			return nil
		}
		var s string
		if err := json.Unmarshal(data, &s); err == nil {
			*l = Label(strings.TrimSpace(s))
		}
	case 'n':
		if bytesEqualLiteral(data, "null") {
			*l = ""
		}
	case '{':
		var obj struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(data, &obj); err == nil {
			*l = Label(strings.TrimSpace(obj.Name))
		}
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
	data = trimASCIIWhitespace(data)
	if len(data) == 0 || bytesEqualLiteral(data, "null") {
		*b = false
		return nil
	}
	if bytesEqualLiteral(data, "true") {
		*b = true
		return nil
	}
	if bytesEqualLiteral(data, "false") {
		*b = false
		return nil
	}
	if data[0] != '"' {
		return nil
	}
	if content, ok := unescapedASCIIString(data); ok {
		content = trimASCIIWhitespace(content)
		*b = FlexBool(len(content) > 0 && !equalFoldASCII(content, "false"))
		return nil
	}
	var sv string
	if err := json.Unmarshal(data, &sv); err == nil {
		sv = strings.TrimSpace(sv)
		*b = FlexBool(sv != "" && !strings.EqualFold(sv, "false"))
	}
	return nil
}

func trimASCIIWhitespace(data []byte) []byte {
	for len(data) > 0 && isASCIIWhitespace(data[0]) {
		data = data[1:]
	}
	for len(data) > 0 && isASCIIWhitespace(data[len(data)-1]) {
		data = data[:len(data)-1]
	}
	return data
}

func isASCIIWhitespace(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\v', '\f', '\r':
		return true
	}
	return false
}

func bytesEqualLiteral(data []byte, literal string) bool {
	if len(data) != len(literal) {
		return false
	}
	for i, c := range data {
		if c != literal[i] {
			return false
		}
	}
	return true
}

func equalFoldASCII(data []byte, lower string) bool {
	if len(data) != len(lower) {
		return false
	}
	for i, c := range data {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}

func unescapedASCIIString(data []byte) ([]byte, bool) {
	if len(data) < 2 || data[0] != '"' || data[len(data)-1] != '"' {
		return nil, false
	}
	content := data[1 : len(data)-1]
	for _, c := range content {
		if c < 0x20 || c >= 0x80 || c == '\\' || c == '"' {
			return nil, false
		}
	}
	return content, true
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
