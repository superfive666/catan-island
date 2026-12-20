package admin

// JSON forms of the admin API (contracts/openapi.yaml Admin* schemas, docs/ADMIN-DESIGN.md §8.3). Arrays are never
// nil and optional scalars are explicit nulls (pointers without omitempty).

// RangeView is AdminRange.
type RangeView struct {
	From     string `json:"from"`
	To       string `json:"to"`
	TZOffset int    `json:"tz_offset"`
	Days     int    `json:"days"`
}

// ReportMeta is the header every report carries.
type ReportMeta struct {
	Range           RangeView `json:"range"`
	GeneratedAt     string    `json:"generated_at"`
	CacheAgeSeconds int       `json:"cache_age_seconds"`
}

// ScanMeta is the truncation header of scan reports.
type ScanMeta struct {
	Truncated bool `json:"truncated"`
	Scanned   int  `json:"scanned"`
}

// SessionView is AdminSession; Token is set only in the login response.
type SessionView struct {
	Token              *string `json:"token"`
	CreatedAt          string  `json:"created_at"`
	ExpiresAt          string  `json:"expires_at"`
	IdleTimeoutSeconds int     `json:"idle_timeout_seconds"`
	IP                 string  `json:"ip"`
	SessionID8         string  `json:"session_id8"`
}

// ActorCounts is AdminActorCounts.
type ActorCounts struct {
	Human    int64 `json:"human"`
	Bot      int64 `json:"bot"`
	Timeout  int64 `json:"timeout"`
	Fallback int64 `json:"fallback"`
}

func (c *ActorCounts) add(actor string, n int64) {
	switch actor {
	case "human":
		c.Human += n
	case "bot":
		c.Bot += n
	case "timeout":
		c.Timeout += n
	case "fallback":
		c.Fallback += n
	}
}

// WinnerView is AdminWinner.
type WinnerView struct {
	Seat     int     `json:"seat"`
	Kind     string  `json:"kind"`
	UserID   *int64  `json:"user_id"`
	Nickname *string `json:"nickname"`
	BotName  *string `json:"bot_name"`
}

// GameSummary is AdminGameSummary.
type GameSummary struct {
	ID              int64       `json:"id"`
	RoomNumber      string      `json:"room_number"`
	Status          string      `json:"status"`
	StartedAt       string      `json:"started_at"`
	FinishedAt      *string     `json:"finished_at"`
	DurationSeconds int64       `json:"duration_seconds"`
	Rounds          int         `json:"rounds"`
	Players         int         `json:"players"`
	Humans          int         `json:"humans"`
	Bots            int         `json:"bots"`
	Actions         int64       `json:"actions"`
	Winner          *WinnerView `json:"winner"`
}

// AuditView is AdminAuditEntry.
type AuditView struct {
	ID         int64          `json:"id"`
	At         string         `json:"at"`
	Action     string         `json:"action"`
	TargetType string         `json:"target_type"`
	TargetID   *string        `json:"target_id"`
	Outcome    string         `json:"outcome"`
	IP         string         `json:"ip"`
	SessionID8 *string        `json:"session_id8"`
	Detail     map[string]any `json:"detail"`
}

// UserStats is the stats object of AdminUserSummary.
type UserStats struct {
	GamesPlayed int64   `json:"games_played"`
	Wins        int64   `json:"wins"`
	Losses      int64   `json:"losses"`
	WinRate     float64 `json:"win_rate"`
}

// UserSummary is AdminUserSummary.
type UserSummary struct {
	ID          int64     `json:"id"`
	Nickname    string    `json:"nickname"`
	Kind        string    `json:"kind"`
	Gender      string    `json:"gender"`
	CreatedAt   string    `json:"created_at"`
	LastLoginAt *string   `json:"last_login_at"`
	Stats       UserStats `json:"stats"`
	Status      string    `json:"status"`
	Online      bool      `json:"online"`
	InRoom      *string   `json:"in_room"`
}

// UserList is AdminUserList.
type UserList struct {
	Total  int64         `json:"total"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
	Users  []UserSummary `json:"users"`
}

// BanView is the ban object of AdminUserDetail.
type BanView struct {
	At     string `json:"at"`
	Reason string `json:"reason"`
}

// UserGameView is one recent game of AdminUserDetail.
type UserGameView struct {
	GameID          int64  `json:"game_id"`
	RoomNumber      string `json:"room_number"`
	Status          string `json:"status"`
	Seat            int    `json:"seat"`
	Outcome         string `json:"outcome"`
	StartedAt       string `json:"started_at"`
	DurationSeconds int64  `json:"duration_seconds"`
}

// UserDetail is AdminUserDetail: the summary plus detail fields.
type UserDetail struct {
	UserSummary
	UpdatedAt      string         `json:"updated_at"`
	Ban            *BanView       `json:"ban"`
	SessionsActive int64          `json:"sessions_active"`
	RecentGames    []UserGameView `json:"recent_games"`
	ActionMix      ActorCounts    `json:"action_mix"`
	Audit          []AuditView    `json:"audit"`
}

// Effects is the effects object of AdminModerationResult.
type Effects struct {
	SessionsRevoked int     `json:"sessions_revoked"`
	Disconnected    bool    `json:"disconnected"`
	RoomNumber      *string `json:"room_number"`
	RoomEffect      string  `json:"room_effect"`
}

// ModerationResult is AdminModerationResult.
type ModerationResult struct {
	User    UserSummary `json:"user"`
	Changed bool        `json:"changed"`
	Effects Effects     `json:"effects"`
}

// RoomActionResult is AdminRoomActionResult.
type RoomActionResult struct {
	RoomNumber string `json:"room_number"`
	GameID     *int64 `json:"game_id"`
	Effect     string `json:"effect"`
}

// LiveOwner is the owner object of a live room.
type LiveOwner struct {
	UserID   int64  `json:"user_id"`
	Nickname string `json:"nickname"`
}

// LiveSeat is one seat of a live room.
type LiveSeat struct {
	Seat     int     `json:"seat"`
	Kind     string  `json:"kind"`
	UserID   *int64  `json:"user_id"`
	Nickname *string `json:"nickname"`
	BotName  *string `json:"bot_name"`
	Online   *bool   `json:"online"`
	LeftGame bool    `json:"left_game"`
}

// LiveGame is the game object of a live room.
type LiveGame struct {
	ID          int64  `json:"id"`
	Phase       string `json:"phase"`
	Round       int    `json:"round"`
	CurrentSeat int    `json:"current_seat"`
	Version     int    `json:"version"`
	PublicVP    []int  `json:"public_vp"`
}

// LiveRoom is one room of AdminLiveRooms.
type LiveRoom struct {
	Number      string     `json:"number"`
	Status      string     `json:"status"`
	HasPassword bool       `json:"has_password"`
	MaxPlayers  int        `json:"max_players"`
	MaxRounds   int        `json:"max_rounds"`
	Owner       LiveOwner  `json:"owner"`
	CreatedAt   string     `json:"created_at"`
	UpdatedAt   string     `json:"updated_at"`
	IdleSeconds int64      `json:"idle_seconds"`
	Seats       []LiveSeat `json:"seats"`
	Game        *LiveGame  `json:"game"`
}

// LiveRooms is AdminLiveRooms.
type LiveRooms struct {
	GeneratedAt string     `json:"generated_at"`
	Rooms       []LiveRoom `json:"rooms"`
}

// GameList is AdminGameList.
type GameList struct {
	Total  int64         `json:"total"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
	Games  []GameSummary `json:"games"`
}

// Awards is the awards object of AdminGameDetail.
type Awards struct {
	LongestRouteSeat *int `json:"longest_route_seat"`
	LargestArmySeat  *int `json:"largest_army_seat"`
}

// GameSeatView is one seat of AdminGameDetail. VP is set only for a finished game at game_over.
type GameSeatView struct {
	Seat          int         `json:"seat"`
	Kind          string      `json:"kind"`
	UserID        *int64      `json:"user_id"`
	Nickname      *string     `json:"nickname"`
	BotName       *string     `json:"bot_name"`
	LeftGame      bool        `json:"left_game"`
	TurnPosition  int         `json:"turn_position"`
	Outcome       string      `json:"outcome"`
	VP            *int        `json:"vp"`
	PublicVP      int         `json:"public_vp"`
	KnightsPlayed int         `json:"knights_played"`
	RouteLength   int         `json:"route_length"`
	Actions       ActorCounts `json:"actions"`
}

// GameDice is the dice object of AdminGameDetail: Sums[i] counts the sum i+2.
type GameDice struct {
	Rolls int64   `json:"rolls"`
	Sums  []int64 `json:"sums"`
}

// GameDetail is AdminGameDetail.
type GameDetail struct {
	ID              int64            `json:"id"`
	RoomNumber      string           `json:"room_number"`
	Status          string           `json:"status"`
	StartedAt       string           `json:"started_at"`
	FinishedAt      *string          `json:"finished_at"`
	DurationSeconds int64            `json:"duration_seconds"`
	Rounds          int              `json:"rounds"`
	MaxRounds       int              `json:"max_rounds"`
	Players         int              `json:"players"`
	Humans          int              `json:"humans"`
	Bots            int              `json:"bots"`
	Actions         int64            `json:"actions"`
	Phase           string           `json:"phase"`
	Winner          *WinnerView      `json:"winner"`
	Awards          Awards           `json:"awards"`
	Seats           []GameSeatView   `json:"seats"`
	Dice            GameDice         `json:"dice"`
	ActionTypes     map[string]int64 `json:"action_types"`
}

// AuditList is AdminAuditList.
type AuditList struct {
	Total   int64       `json:"total"`
	Limit   int         `json:"limit"`
	Offset  int         `json:"offset"`
	Entries []AuditView `json:"entries"`
}
