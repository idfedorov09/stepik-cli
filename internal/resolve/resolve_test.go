package resolve

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		in   string
		want Ref
	}{
		{"58852", Ref{KindUnknown, 58852, 0}},
		{"https://stepik.org/course/58852/syllabus", Ref{KindCourse, 58852, 0}},
		{"https://stepik.org/course/Поколение-Python-курс-для-начинающих-58852/", Ref{KindCourse, 58852, 0}},
		{"https://stepik.org/lesson/290248/step/5?unit=271724", Ref{KindLessonStep, 290248, 5}},
		{"https://stepik.org/lesson/%D0%9E-%D0%BA%D1%83%D1%80%D1%81%D0%B5-290248/step/2", Ref{KindLessonStep, 290248, 2}},
		{"stepik.org/lesson/290248", Ref{KindLesson, 290248, 0}},
	}
	for _, tt := range tests {
		got, err := Parse(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v, nil", tt.in, got, err, tt.want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, in := range []string{"https://example.com/foo", "", "not a url"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) error = nil, want error", in)
		}
	}
}

func TestCourseAndLesson(t *testing.T) {
	if _, err := Course("https://stepik.org/lesson/1/step/2"); err == nil {
		t.Error("Course(step URL) error = nil, want error")
	}
	if id, err := Lesson("https://stepik.org/lesson/7/step/2"); err != nil || id != 7 {
		t.Errorf("Lesson(step URL) = %d, %v; want 7, nil", id, err)
	}
	if _, err := Lesson("https://stepik.org/course/9"); err == nil {
		t.Error("Lesson(course URL) error = nil, want error")
	}
}
