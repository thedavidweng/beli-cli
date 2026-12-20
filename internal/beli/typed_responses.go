package beli

type PaginatedResponse[T any] struct {
	Count    int     `json:"count"`
	Next     *string `json:"next"`
	Previous *string `json:"previous"`
	Results  []T     `json:"results"`
}

type StructuredFormatting struct {
	MainText      string `json:"main_text"`
	SecondaryText string `json:"secondary_text"`
}

type SearchPrediction struct {
	Business             int                  `json:"business"`
	PlaceID              string               `json:"place_id"`
	Description          string               `json:"description"`
	DefaultCategory      string               `json:"default_category"`
	StructuredFormatting StructuredFormatting `json:"structured_formatting"`
}

type SearchAppResponse struct {
	Predictions []SearchPrediction `json:"predictions"`
}

type MemberProfile struct {
	ID                 string  `json:"id"`
	FirstName          string  `json:"first_name"`
	LastName           string  `json:"last_name"`
	FullName           string  `json:"full_name"`
	CreatedAt          string  `json:"created_dt"`
	Username           string  `json:"username"`
	InstagramURL       *string `json:"instagram_url"`
	TikTokURL          *string `json:"tiktok_url"`
	Photo              *string `json:"photo"`
	ProfilePhoto       string  `json:"profile_photo"`
	Public             bool    `json:"public"`
	School             *string `json:"school"`
	Company            *string `json:"company"`
	HasSupperClub      bool    `json:"has_supper_club"`
	HasVIP             bool    `json:"has_vip"`
	IsPlaylistEligible bool    `json:"is_playlist_eligible"`
}

type MemberSearchResponse struct {
	Count    int             `json:"count"`
	Next     *string         `json:"next"`
	Previous *string         `json:"previous"`
	Results  []MemberProfile `json:"results"`
}

type GuideActor struct {
	UserID       string  `json:"user_id"`
	Username     string  `json:"username"`
	FullName     string  `json:"full_name"`
	FirstName    string  `json:"first_name"`
	LastName     string  `json:"last_name"`
	ProfilePhoto *string `json:"profile_photo"`
}

type GuideCollaborator struct {
	GuideActor
	Status         string `json:"status"`
	IsCollaborator *bool  `json:"is_collaborator"`
}

type GuideDisplayPhoto struct {
	Photo
	Likes []string `json:"likes"`
}

type GuideSummary struct {
	ID                  int                 `json:"id"`
	Name                string              `json:"name"`
	FullTitle           string              `json:"full_title"`
	HScrollTitle        string              `json:"hscroll_title"`
	Subtitle            string              `json:"subtitle"`
	DisplayPhoto        *GuideDisplayPhoto  `json:"display_photo"`
	ListField           string              `json:"list_field"`
	Category            any                 `json:"category"`
	Categories          []string            `json:"categories"`
	City                string              `json:"city"`
	Cities              []string            `json:"cities"`
	Audience            string              `json:"audience"`
	IsDraft             bool                `json:"is_draft"`
	Draft               bool                `json:"draft"`
	Paid                bool                `json:"paid"`
	IsUserGuide         bool                `json:"is_user_guide"`
	Description         string              `json:"description"`
	IsCollaborative     bool                `json:"is_collaborative"`
	Collaborators       []GuideCollaborator `json:"collaborators"`
	IsOwner             bool                `json:"is_owner"`
	Owner               *GuideActor         `json:"owner"`
	Source              string              `json:"source"`
	RecAskID            any                 `json:"rec_ask_id"`
	FilterKey           string              `json:"filter_key"`
	FilterValue         string              `json:"filter_value"`
	TotalCount          int                 `json:"total_count"`
	CanAddItems         bool                `json:"can_add_items"`
	CanDelete           bool                `json:"can_delete"`
	CanReorder          bool                `json:"can_reorder"`
	CanAddCollaborator  bool                `json:"can_add_collaborator"`
	CanMarkPaid         bool                `json:"can_mark_paid"`
	ShowCrown           bool                `json:"show_crown"`
	HideEditNotesOption bool                `json:"hide_edit_notes_option"`
}

type UserGuideListResponse struct {
	Results []GuideSummary `json:"results"`
}

type GuideItem struct {
	Business int        `json:"business"`
	Guide    int        `json:"guide"`
	AddedBy  GuideActor `json:"added_by"`
}

type UserGuideItemsResponse struct {
	Results []GuideItem `json:"results"`
}

type PublishedListSummary struct {
	ID                int     `json:"id"`
	Title             string  `json:"title"`
	Description       string  `json:"description"`
	CoverPhoto        *string `json:"cover_photo"`
	Ranked            bool    `json:"ranked"`
	LongTitle         bool    `json:"long_title"`
	Category          string  `json:"category"`
	Keywords          []any   `json:"keywords"`
	UserSetting       any     `json:"user_setting"`
	QuickLink         string  `json:"quick_link"`
	CustomButtonLabel *string `json:"custom_button_label"`
	CustomButtonURL   *string `json:"custom_button_url"`
	Reservations      bool    `json:"reservations"`
	Delivery          bool    `json:"delivery"`
	Status            string  `json:"status"`
}

type PublishedListResponse struct {
	Count    int                    `json:"count"`
	Next     *string                `json:"next"`
	Previous *string                `json:"previous"`
	Results  []PublishedListSummary `json:"results"`
}

type PhotoListResponse struct {
	Count    int     `json:"count"`
	Next     *string `json:"next"`
	Previous *string `json:"previous"`
	Results  []Photo `json:"results"`
}
