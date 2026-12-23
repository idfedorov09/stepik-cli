package subtitles

import "testing"

func TestPlainText(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "webvtt with markup and duplicates",
			in:   "WEBVTT\n\n1\n00:00:01.000 --> 00:00:03.000\nПривет, <i>мир</i>\n\n2\n00:00:03.000 --> 00:00:05.000\nПривет, мир\n\n3\n00:00:05.000 --> 00:00:06.000\nПока",
			want: "Привет, мир Пока",
		},
		{
			name: "srt with CRLF",
			in:   "1\r\n00:00:01,000 --> 00:00:02,000\r\nHello\r\n",
			want: "Hello",
		},
		{name: "empty", in: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PlainText(tt.in); got != tt.want {
				t.Errorf("PlainText() = %q, want %q", got, tt.want)
			}
		})
	}
}
