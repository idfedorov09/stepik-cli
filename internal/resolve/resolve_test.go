package resolve

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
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
	for _, c := range cases {
		got, err := Parse(c.in)
		if err != nil || got != c.want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", c.in, got, err, c.want)
		}
	}
	if _, err := Parse("https://example.com/foo"); err == nil {
		t.Error("ожидалась ошибка для чужой ссылки")
	}
	if _, err := Course("https://stepik.org/lesson/1/step/2"); err == nil {
		t.Error("ссылка на шаг не должна приниматься как курс")
	}
}
