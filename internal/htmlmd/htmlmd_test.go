package htmlmd

import "testing"

func TestConvert(t *testing.T) {
	in := `<p>Дано число <code>n</code>. <strong>Выведите</strong> его.</p>
<ul><li>один</li><li>два</li></ul>
<pre><code>print(1)
print(2)</code></pre>
<p><a href="https://x.y">ссылка</a><br>строка</p>`
	want := "Дано число `n`. **Выведите** его.\n\n- один\n- два\n\n```\nprint(1)\nprint(2)\n```\n\n[ссылка](https://x.y)\nстрока"
	if got := Convert(in); got != want {
		t.Errorf("\ngot:\n%q\nwant:\n%q", got, want)
	}
}
