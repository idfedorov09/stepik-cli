package api

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Flex — число, которое API иногда отдаёт строкой ("1.0").
type Flex float64

func (f *Flex) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		*f = 0
		return nil
	}
	*f = Flex(v)
	return nil
}

// FlexTime — время, которое API отдаёт то строкой ISO, то числом (unix-секунды, иногда мс).
// После разбора всегда хранится как строка RFC3339 (UTC) или "".
type FlexTime string

func (f *FlexTime) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*f = ""
		return nil
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		sec := int64(v)
		if sec > 1e11 { // миллисекунды
			sec /= 1000
		}
		*f = FlexTime(time.Unix(sec, 0).UTC().Format(time.RFC3339))
		return nil
	}
	*f = FlexTime(s)
	return nil
}

type Stepics struct {
	ID   int `json:"id"`
	User int `json:"user"`
}

type User struct {
	ID         int    `json:"id"`
	FullName   string `json:"full_name"`
	Alias      string `json:"alias"`
	Reputation int    `json:"reputation"`
	Knowledge  int    `json:"knowledge"`
	Solved     int    `json:"solved_steps_count"`
	JoinDate   string `json:"join_date"`
	ShortBio   string `json:"short_bio"`
	IsGuest    bool   `json:"is_guest"`
}

type Course struct {
	ID                     int      `json:"id"`
	Title                  string   `json:"title"`
	Slug                   string   `json:"slug"`
	Summary                string   `json:"summary"`
	Description            string   `json:"description"`
	Workload               string   `json:"workload"`
	TargetAudience         string   `json:"target_audience"`
	Requirements           string   `json:"requirements"`
	Language               string   `json:"language"`
	Difficulty             string   `json:"difficulty"`
	Sections               []int    `json:"sections"`
	TotalUnits             int      `json:"total_units"`
	Enrollment             *int     `json:"enrollment"`
	Progress               string   `json:"progress"`
	LastStep               string   `json:"last_step"`
	IsPaid                 bool     `json:"is_paid"`
	Price                  any      `json:"price"`
	CurrencyCode           string   `json:"currency_code"`
	LearnersCount          int      `json:"learners_count"`
	ReviewSummary          int      `json:"review_summary"`
	Owner                  int      `json:"owner"`
	Authors                []int    `json:"authors"`
	CertificateRegular     *Flex    `json:"certificate_regular_threshold"`
	CertificateDistinction *Flex    `json:"certificate_distinction_threshold"`
	IsCertificateIssued    bool     `json:"is_certificate_issued"`
	CanonicalURL           string   `json:"canonical_url"`
	BeginDate              string   `json:"begin_date"`
	EndDate                string   `json:"end_date"`
	LastDeadline           string   `json:"last_deadline"`
	Tags                   []int    `json:"tags"`
	IsEnabled              bool     `json:"is_enabled"`
	IsPublic               bool     `json:"is_public"`
	Acquired               []string `json:"acquired_skills"`
}

type Section struct {
	ID           int    `json:"id"`
	Course       int    `json:"course"`
	Units        []int  `json:"units"`
	Position     int    `json:"position"`
	Title        string `json:"title"`
	Progress     string `json:"progress"`
	BeginDate    string `json:"begin_date"`
	SoftDeadline string `json:"soft_deadline"`
	HardDeadline string `json:"hard_deadline"`
	IsExam       bool   `json:"is_exam"`
}

type Unit struct {
	ID       int    `json:"id"`
	Section  int    `json:"section"`
	Lesson   int    `json:"lesson"`
	Position int    `json:"position"`
	Progress string `json:"progress"`
}

type Lesson struct {
	ID             int    `json:"id"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Steps          []int  `json:"steps"`
	Progress       string `json:"progress"`
	TimeToComplete int    `json:"time_to_complete"`
}

type Video struct {
	ID       int `json:"id"`
	Duration int `json:"duration"`
	Urls     []struct {
		Quality string `json:"quality"`
		URL     string `json:"url"`
	} `json:"urls"`
}

type SubtitleFile struct {
	Language string `json:"language_code"`
	URL      string `json:"url"`
}

type Block struct {
	Name      string          `json:"name"`
	Text      string          `json:"text"`
	Video     *Video          `json:"video"`
	Options   json.RawMessage `json:"options"`
	Subtitles []SubtitleFile  `json:"subtitle_files"`
}

type Step struct {
	ID              int     `json:"id"`
	Lesson          int     `json:"lesson"`
	Position        int     `json:"position"`
	Status          string  `json:"status"`
	Block           Block   `json:"block"`
	Progress        string  `json:"progress"`
	Worth           Flex    `json:"worth"`
	CorrectRatio    float64 `json:"correct_ratio"`
	DiscussionProxy string  `json:"discussion_proxy"`
	Discussions     int     `json:"discussions_count"`
	MaxSubmissions  int     `json:"max_submissions_count"`
	HasRestrictions bool    `json:"has_submissions_restrictions"`
	PassedBy        int     `json:"passed_by"`
	ViewedBy        int     `json:"viewed_by"`
}

// IsQuiz — шаг с проверяемым ответом (не чистая теория).
func (s Step) IsQuiz() bool { return s.Block.Name != "text" && s.Block.Name != "video" }

type Progress struct {
	ID           string   `json:"id"`
	LastViewed   FlexTime `json:"last_viewed"`
	Score        Flex     `json:"score"`
	Cost         Flex     `json:"cost"`
	NSteps       int      `json:"n_steps"`
	NStepsPassed int      `json:"n_steps_passed"`
	IsPassed     bool     `json:"is_passed"`
}

type UserCourse struct {
	ID         int      `json:"id"`
	Course     int      `json:"course"`
	IsFavorite bool     `json:"is_favorite"`
	IsPinned   bool     `json:"is_pinned"`
	IsArchived bool     `json:"is_archived"`
	LastViewed FlexTime `json:"last_viewed"`
}

type LastStep struct {
	ID     string `json:"id"`
	Unit   int    `json:"unit"`
	Lesson int    `json:"lesson"`
	Step   int    `json:"step"`
}

type Submission struct {
	ID       int             `json:"id"`
	Status   string          `json:"status"`
	Score    Flex            `json:"score"`
	Hint     string          `json:"hint"`
	Feedback json.RawMessage `json:"feedback,omitempty"`
	Time     string          `json:"time"`
	Reply    json.RawMessage `json:"reply,omitempty"`
	Attempt  int             `json:"attempt"`
}

type Attempt struct {
	ID      int             `json:"id"`
	Dataset json.RawMessage `json:"dataset,omitempty"`
	Time    string          `json:"time"`
	Status  string          `json:"status"`
	Step    int             `json:"step"`
	User    int             `json:"user"`
}

// CodeReply — reply для шагов с кодом.
type CodeReply struct {
	Language string `json:"language"`
	Code     string `json:"code"`
}

type DiscussionProxy struct {
	ID          string `json:"id"`
	Discussions []int  `json:"discussions"`
}

type Comment struct {
	ID             int    `json:"id"`
	Parent         *int   `json:"parent"`
	User           int    `json:"user"`
	UserRole       string `json:"user_role"`
	Time           string `json:"time"`
	Text           string `json:"text"`
	ReplyCount     int    `json:"reply_count"`
	Replies        []int  `json:"replies"`
	IsDeleted      bool   `json:"is_deleted"`
	IsPinned       bool   `json:"is_pinned"`
	IsStaffReplied bool   `json:"is_staff_replied"`
}

type SearchResult struct {
	Course       int    `json:"course"`
	CourseTitle  string `json:"course_title"`
	TargetType   string `json:"target_type"`
	Lesson       int    `json:"lesson"`
	LessonTitle  string `json:"lesson_title"`
	Step         int    `json:"step"`
	StepPosition int    `json:"step_position"`
}

type ReviewSummary struct {
	ID           int     `json:"id"`
	Course       int     `json:"course"`
	Average      float64 `json:"average"`
	Count        int     `json:"count"`
	Distribution []int   `json:"distribution"`
}

type CourseReview struct {
	ID         int    `json:"id"`
	Course     int    `json:"course"`
	User       int    `json:"user"`
	Score      int    `json:"score"`
	Text       string `json:"text"`
	ReplyText  string `json:"reply_text"`
	CreateDate string `json:"create_date"`
}

type WishItem struct {
	ID         int    `json:"id"`
	Course     int    `json:"course"`
	CreateDate string `json:"create_date"`
}

type Notification struct {
	ID       int    `json:"id"`
	IsUnread bool   `json:"is_unread"`
	Time     string `json:"time"`
	Type     string `json:"type"`
	HTMLText string `json:"html_text"`
	Courses  []int  `json:"courses"`
}

type CourseGrade struct {
	ID           int             `json:"id"`
	Course       int             `json:"course"`
	Score        Flex            `json:"score"`
	Rank         int             `json:"rank"`
	RankMax      int             `json:"rank_max"`
	RankPosition int             `json:"rank_position"`
	UsersCount   int             `json:"users_count"`
	DateJoined   string          `json:"date_joined"`
	LastViewed   FlexTime        `json:"last_viewed"`
	CertURL      string          `json:"certificate_url"`
	CertIssued   string          `json:"certificate_issue_date"`
	CertRegular  string          `json:"certificate_issue_regular_date"`
	CertDistinct string          `json:"certificate_issue_distinction_date"`
	Results      json.RawMessage `json:"results,omitempty"`
}

type Certificate struct {
	ID          int    `json:"id"`
	Course      int    `json:"course"`
	CourseTitle string `json:"course_title"`
	IssueDate   string `json:"issue_date"`
	Grade       any    `json:"grade"`
	Type        string `json:"type"`
	URL         string `json:"url"`
}

type Activity struct {
	ID            int   `json:"id"`
	Pins          []int `json:"pins"`
	CurrentStreak int   `json:"current_streak"`
	LongestStreak int   `json:"longest_streak"`
}
