package stepik

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// Number is a float that the API sometimes encodes as a string ("1.0").
// Malformed values decode as zero.
type Number float64

// UnmarshalJSON implements json.Unmarshaler.
func (n *Number) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		v = 0
	}
	*n = Number(v)
	return nil
}

// Timestamp is a point in time that the API encodes either as an ISO 8601
// string or as a Unix timestamp in seconds or milliseconds. It is normalized to
// an RFC 3339 string in UTC; an absent value is "".
type Timestamp string

// msThreshold separates Unix seconds from milliseconds: 1e11 seconds is
// far in the future, while 1e11 milliseconds is 1973.
const msThreshold = 1e11

// UnmarshalJSON implements json.Unmarshaler.
func (t *Timestamp) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*t = ""
		return nil
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		sec := int64(v)
		if v > msThreshold {
			sec = int64(v / 1000)
		}
		*t = Timestamp(time.Unix(sec, 0).UTC().Format(time.RFC3339))
		return nil
	}
	*t = Timestamp(s)
	return nil
}

// String returns the timestamp in RFC 3339 form.
func (t Timestamp) String() string { return string(t) }

// Stepics describes the platform and the requesting user (id 1 is "current").
type Stepics struct {
	ID   int `json:"id"`
	User int `json:"user"`
}

// User is a public user profile.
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

// Course is a course with its top-level metadata.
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
	CertificateRegular     *Number  `json:"certificate_regular_threshold"`
	CertificateDistinction *Number  `json:"certificate_distinction_threshold"`
	IsPublic               bool     `json:"is_public"`
	AcquiredSkills         []string `json:"acquired_skills"`
}

// Enrolled reports whether the current user is enrolled in the course.
func (c Course) Enrolled() bool { return c.Enrollment != nil }

// Section is a module of a course.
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

// Unit places a lesson inside a section.
type Unit struct {
	ID       int    `json:"id"`
	Section  int    `json:"section"`
	Lesson   int    `json:"lesson"`
	Position int    `json:"position"`
	Progress string `json:"progress"`
}

// Lesson is an ordered list of steps.
type Lesson struct {
	ID             int    `json:"id"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Steps          []int  `json:"steps"`
	Progress       string `json:"progress"`
	TimeToComplete int    `json:"time_to_complete"`
}

// VideoURL is a video rendition of a given quality.
type VideoURL struct {
	Quality string `json:"quality"`
	URL     string `json:"url"`
}

// Video is the video attached to a video step.
type Video struct {
	ID       int        `json:"id"`
	Duration int        `json:"duration"`
	URLs     []VideoURL `json:"urls"`
}

// SubtitleFile is a subtitle track of a video.
type SubtitleFile struct {
	Language string `json:"language_code"`
	URL      string `json:"url"`
}

// Block is the content of a step.
type Block struct {
	Name      string          `json:"name"`
	Text      string          `json:"text"`
	Video     *Video          `json:"video"`
	Options   json.RawMessage `json:"options"`
	Subtitles []SubtitleFile  `json:"subtitle_files"`
}

// Step types that carry no gradable answer.
const (
	StepTypeText  = "text"
	StepTypeVideo = "video"
)

// Step is a single page of a lesson: theory, video or a quiz.
type Step struct {
	ID              int     `json:"id"`
	Lesson          int     `json:"lesson"`
	Position        int     `json:"position"`
	Status          string  `json:"status"`
	Block           Block   `json:"block"`
	Progress        string  `json:"progress"`
	Worth           Number  `json:"worth"`
	CorrectRatio    float64 `json:"correct_ratio"`
	DiscussionProxy string  `json:"discussion_proxy"`
	DiscussionCount int     `json:"discussions_count"`
	MaxSubmissions  int     `json:"max_submissions_count"`
	PassedBy        int     `json:"passed_by"`
	ViewedBy        int     `json:"viewed_by"`
}

// IsQuiz reports whether the step has a gradable answer.
func (s Step) IsQuiz() bool { return s.Block.Name != StepTypeText && s.Block.Name != StepTypeVideo }

// Progress is the learner's progress on a course, section, lesson or step.
type Progress struct {
	ID           string    `json:"id"`
	LastViewed   Timestamp `json:"last_viewed"`
	Score        Number    `json:"score"`
	Cost         Number    `json:"cost"`
	NSteps       int       `json:"n_steps"`
	NStepsPassed int       `json:"n_steps_passed"`
	IsPassed     bool      `json:"is_passed"`
}

// UserCourse links the current user to a course they joined.
type UserCourse struct {
	ID         int       `json:"id"`
	Course     int       `json:"course"`
	IsFavorite bool      `json:"is_favorite"`
	IsPinned   bool      `json:"is_pinned"`
	IsArchived bool      `json:"is_archived"`
	LastViewed Timestamp `json:"last_viewed"`
}

// LastStep is the last step the user viewed in a course.
type LastStep struct {
	ID     string `json:"id"`
	Unit   int    `json:"unit"`
	Lesson int    `json:"lesson"`
	Step   int    `json:"step"`
}

// Submission statuses.
const (
	StatusCorrect    = "correct"
	StatusWrong      = "wrong"
	StatusEvaluation = "evaluation"
)

// Submission is an answer the user submitted for an attempt.
type Submission struct {
	ID       int             `json:"id"`
	Status   string          `json:"status"`
	Score    Number          `json:"score"`
	Hint     string          `json:"hint"`
	Feedback json.RawMessage `json:"feedback,omitempty"`
	Time     string          `json:"time"`
	Reply    json.RawMessage `json:"reply,omitempty"`
	Attempt  int             `json:"attempt"`
}

// CodeReply returns the code and language of a programming-task reply.
// ok is false for replies of other step types.
func (s Submission) CodeReply() (code, language string, ok bool) {
	var r struct {
		Language string `json:"language"`
		Code     string `json:"code"`
	}
	if err := json.Unmarshal(s.Reply, &r); err != nil || r.Code == "" {
		return "", "", false
	}
	return r.Code, r.Language, true
}

// Attempt is a generated instance of a quiz the user answers.
type Attempt struct {
	ID      int             `json:"id"`
	Dataset json.RawMessage `json:"dataset,omitempty"`
	Time    string          `json:"time"`
	Status  string          `json:"status"`
	Step    int             `json:"step"`
	User    int             `json:"user"`
}

// DiscussionProxy lists the top-level comments of a step.
type DiscussionProxy struct {
	ID          string `json:"id"`
	Discussions []int  `json:"discussions"`
}

// Comment is a discussion comment.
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

// SearchResult is a catalog search hit.
type SearchResult struct {
	Course       int    `json:"course"`
	CourseTitle  string `json:"course_title"`
	TargetType   string `json:"target_type"`
	Lesson       int    `json:"lesson"`
	LessonTitle  string `json:"lesson_title"`
	Step         int    `json:"step"`
	StepPosition int    `json:"step_position"`
}

// CourseReviewSummary aggregates the ratings of a course.
type CourseReviewSummary struct {
	ID           int     `json:"id"`
	Course       int     `json:"course"`
	Average      float64 `json:"average"`
	Count        int     `json:"count"`
	Distribution []int   `json:"distribution"`
}

// CourseReview is a learner's review of a course.
type CourseReview struct {
	ID         int    `json:"id"`
	Course     int    `json:"course"`
	User       int    `json:"user"`
	Score      int    `json:"score"`
	Text       string `json:"text"`
	ReplyText  string `json:"reply_text"`
	CreateDate string `json:"create_date"`
}

// WishListItem is a course in the user's wish list.
type WishListItem struct {
	ID         int    `json:"id"`
	Course     int    `json:"course"`
	CreateDate string `json:"create_date"`
}

// Notification is a user notification.
type Notification struct {
	ID       int    `json:"id"`
	IsUnread bool   `json:"is_unread"`
	Time     string `json:"time"`
	Type     string `json:"type"`
	HTMLText string `json:"html_text"`
	Courses  []int  `json:"courses"`
}

// CourseGrade is the user's grade book entry for a course.
type CourseGrade struct {
	ID                      int             `json:"id"`
	Course                  int             `json:"course"`
	Score                   Number          `json:"score"`
	Rank                    int             `json:"rank"`
	RankMax                 int             `json:"rank_max"`
	RankPosition            int             `json:"rank_position"`
	UsersCount              int             `json:"users_count"`
	DateJoined              string          `json:"date_joined"`
	LastViewed              Timestamp       `json:"last_viewed"`
	CertificateURL          string          `json:"certificate_url"`
	CertificateIssueDate    string          `json:"certificate_issue_date"`
	CertificateRegularDate  string          `json:"certificate_issue_regular_date"`
	CertificateDistinctDate string          `json:"certificate_issue_distinction_date"`
	Results                 json.RawMessage `json:"results,omitempty"`
}

// Certificate is a certificate issued to the user.
type Certificate struct {
	ID          int    `json:"id"`
	Course      int    `json:"course"`
	CourseTitle string `json:"course_title"`
	IssueDate   string `json:"issue_date"`
	Grade       any    `json:"grade"`
	Type        string `json:"type"`
	URL         string `json:"url"`
}

// UserActivity holds the user's daily solved-step counts and streaks.
type UserActivity struct {
	ID            int   `json:"id"`
	Pins          []int `json:"pins"`
	CurrentStreak int   `json:"current_streak"`
	LongestStreak int   `json:"longest_streak"`
}

// ResourceName implementations bind each type to its API collection.

func (Stepics) ResourceName() string             { return "stepics" }
func (User) ResourceName() string                { return "users" }
func (Course) ResourceName() string              { return "courses" }
func (Section) ResourceName() string             { return "sections" }
func (Unit) ResourceName() string                { return "units" }
func (Lesson) ResourceName() string              { return "lessons" }
func (Step) ResourceName() string                { return "steps" }
func (Progress) ResourceName() string            { return "progresses" }
func (UserCourse) ResourceName() string          { return "user-courses" }
func (LastStep) ResourceName() string            { return "last-steps" }
func (Submission) ResourceName() string          { return "submissions" }
func (Attempt) ResourceName() string             { return "attempts" }
func (DiscussionProxy) ResourceName() string     { return "discussion-proxies" }
func (Comment) ResourceName() string             { return "comments" }
func (SearchResult) ResourceName() string        { return "search-results" }
func (CourseReviewSummary) ResourceName() string { return "course-review-summaries" }
func (CourseReview) ResourceName() string        { return "course-reviews" }
func (WishListItem) ResourceName() string        { return "wish-lists" }
func (Notification) ResourceName() string        { return "notifications" }
func (CourseGrade) ResourceName() string         { return "course-grades" }
func (Certificate) ResourceName() string         { return "certificates" }
func (UserActivity) ResourceName() string        { return "user-activities" }
