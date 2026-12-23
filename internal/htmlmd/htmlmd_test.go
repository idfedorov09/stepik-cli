package htmlmd

import "testing"

func TestConvert(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "paragraphs, lists, code and links",
			in: `<p>Дано число <code>n</code>. <strong>Выведите</strong> его.</p>
<ul><li>один</li><li>два</li></ul>
<pre><code>print(1)
print(2)</code></pre>
<p><a href="https://x.y">ссылка</a><br>строка</p>`,
			want: "Дано число `n`. **Выведите** его.\n\n- один\n- два\n\n```\nprint(1)\nprint(2)\n```\n\n[ссылка](https://x.y)\nстрока",
		},
		{
			name: "no emphasis inside inline code",
			in:   `<p>В таблице <code><strong>book</strong></code></p>`,
			want: "В таблице `book`",
		},
		{
			name: "ordered nested list",
			in:   `<ol><li>a<ul><li>b</li></ul></li><li>c</li></ol>`,
			want: "1. a\n  - b\n2. c",
		},
		{
			name: "heading and table",
			in:   `<h2>Итог</h2><table><tr><td>a</td><td>b</td></tr></table>`,
			want: "## Итог\n\na | b",
		},
		{name: "empty", in: "  ", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Convert(tt.in); got != tt.want {
				t.Errorf("Convert() =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}
