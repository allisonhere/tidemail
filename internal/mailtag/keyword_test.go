package mailtag

import "testing"

func TestKeywordForNewTags(t *testing.T) {
	free := func(string) bool { return false }
	for name, want := range map[string]string{"servers": "servers", "Home Lab": "Home_Lab", "a(b)": "a_b_", "junk": "tag_junk"} {
		if got := KeywordFor(name, free); got != want {
			t.Errorf("%q = %q, want %q", name, got, want)
		}
	}
	first, second := KeywordFor("日本", free), KeywordFor("中国", free)
	if first == second || ValidateKeyword(first) != nil || ValidateKeyword(second) != nil {
		t.Errorf("non-ASCII names gave %q and %q", first, second)
	}
	if got := KeywordFor("Home Lab", func(k string) bool { return k == "Home_Lab" }); got != "Home_Lab_2" {
		t.Errorf("taken keyword gave %q", got)
	}
}
